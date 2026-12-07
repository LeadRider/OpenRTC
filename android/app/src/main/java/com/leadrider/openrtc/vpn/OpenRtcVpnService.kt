package com.leadrider.openrtc.vpn

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.leadrider.openrtc.MainActivity
import com.leadrider.openrtc.R
import com.leadrider.openrtc.data.AppConfig
import com.leadrider.openrtc.data.TrafficStats
import com.leadrider.openrtc.data.formatTrafficBytes
import com.leadrider.openrtc.mobileapi.Client
import com.leadrider.openrtc.mobileapi.Config as CoreConfig
import com.leadrider.openrtc.mobileapi.Mobileapi
import com.leadrider.openrtc.mobileapi.Protector
import com.leadrider.openrtc.mobileapi.Session
import com.leadrider.openrtc.mobileapi.SessionListener
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Owns the Android TUN interface and the Go packet path.
 *
 * The Go core starts a loopback SOCKS5 listener. This service builds a TUN
 * interface, hands its descriptor to the Go tun2socks engine, and keeps the
 * foreground notification in sync with the core session state.
 */
class OpenRtcVpnService : VpnService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val cleanupStarted = AtomicBoolean(false)

    private var client: Client? = null
    private var descriptor: ParcelFileDescriptor? = null
    private var monitorJob: Job? = null

    @Volatile
    private var trafficBaseline: TrafficStats? = null

    /** Set once the TUN descriptor is handed to tun2socks. */
    @Volatile
    private var tunReady = false

    /** Set after the first connected snapshot; guards against initial idle. */
    @Volatile
    private var sessionActive = false

    @Volatile
    private var running = false

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent == null) {
            // Android can restart a sticky service without the original
            // intent. There is no session to restore, so stop cleanly.
            VpnController.log("service restarted without a session; stopping")
            VpnController.setState(VpnState.Idle)
            stopSelf()
            return START_NOT_STICKY
        }
        when (intent.action) {
            ACTION_STOP -> {
                requestStop()
                return START_NOT_STICKY
            }

            ACTION_START -> {
                val text = intent.getStringExtra(EXTRA_CONFIG)
                if (text.isNullOrBlank()) {
                    VpnController.log("start request without configuration")
                    stopSelf()
                    return START_NOT_STICKY
                }
                val config = runCatching { AppConfig.fromJson(text) }.getOrElse { error ->
                    VpnController.log("invalid configuration: ${error.message}")
                    VpnController.setState(VpnState.Failed("Invalid configuration"))
                    stopSelf()
                    return START_NOT_STICKY
                }
                if (running) {
                    VpnController.log("a session is already running")
                    return START_STICKY
                }
                cleanupStarted.set(false)
                if (!startForegroundCompat(getString(R.string.notification_connecting))) {
                    VpnController.setState(
                        VpnState.Failed("Could not start the foreground service"),
                    )
                    stopSelf()
                    return START_NOT_STICKY
                }
                startTunnel(config)
                return START_STICKY
            }
        }

        return START_NOT_STICKY
    }

    override fun onRevoke() {
        VpnController.log("VPN permission was revoked")
        requestStop()
    }

    override fun onDestroy() {
        running = false
        tunReady = false
        sessionActive = false
        monitorJob?.cancel()
        monitorJob = null

        // Normal shutdown already cleared these fields. If Android destroys
        // the service unexpectedly, release the core and TUN on a detached
        // thread so onDestroy does not block the main thread.
        val core = client
        val pfd = descriptor
        client = null
        descriptor = null
        trafficBaseline = null
        if (core != null || pfd != null) {
            Thread {
                runCatching { core?.stopTun2Socks() }
                runCatching { core?.disconnect() }
                runCatching { core?.setSessionListener(null) }
                runCatching { pfd?.close() }
            }.apply { isDaemon = true }.start()
        }

        scope.cancel()
        super.onDestroy()
    }

    private fun startTunnel(config: AppConfig) {
        running = true
        tunReady = false
        sessionActive = false
        scope.launch {
            var newClient: Client? = null
            try {
                newClient = Mobileapi.newClient()
                client = newClient
                newClient.setProtector(object : Protector {
                    override fun protect(fd: Long): Boolean =
                        this@OpenRtcVpnService.protect(fd.toInt())
                })
                newClient.setSessionListener(object : SessionListener {
                    override fun onSessionUpdate(session: Session) {
                        applySession(session)
                    }
                })

                VpnController.log(
                    "connecting provider=${config.provider} transport=${config.transport} " +
                        "room=${config.endpoint.ifBlank { "-" }}",
                )
                newClient.connect(config.toCoreConfig())

                if (!running) {
                    VpnController.log("start was cancelled before the TUN interface was created")
                    runCatching { newClient.disconnect() }
                    return@launch
                }

                val pfd = establishTun(config)
                descriptor = pfd
                if (!running) {
                    VpnController.log("start was cancelled after TUN establishment")
                    descriptor = null
                    runCatching { pfd.close() }
                    runCatching { newClient.disconnect() }
                    return@launch
                }

                val fd = pfd.detachFd()
                VpnController.log("TUN established: fd=$fd mtu=${config.mtu}")

                newClient.startTun2Socks(fd.toLong(), config.mtu.toLong())
                trafficBaseline = readTraffic(newClient)
                VpnController.setTraffic(0, 0)
                tunReady = true

                applySession(newClient.snapshot())
                monitorJob = scope.launch { monitor(newClient) }
            } catch (error: Throwable) {
                if (!running) {
                    VpnController.log(
                        "connection attempt cancelled: " +
                            (error.message ?: error.javaClass.simpleName),
                    )
                    failCleanup(newClient)
                    return@launch
                }
                VpnController.log(
                    "connection failed: ${error.message ?: error.javaClass.simpleName}",
                )
                VpnController.setState(
                    VpnState.Failed(error.message ?: "Connection failed"),
                )
                running = false
                failCleanup(newClient)
            }
        }
    }

    private fun establishTun(config: AppConfig): ParcelFileDescriptor {
        val builder = Builder()
            .setSession(getString(R.string.app_name))
            .setMtu(config.mtu)
            .addAddress("10.10.0.2", 32)
            .addRoute("0.0.0.0", 0)
            .setBlocking(true)

        if (config.dnsHost().isNotBlank()) {
            builder.addDnsServer(config.dnsHost())
        }
        // IPv6 enters the tunnel too. The gVisor stack answers on both
        // families, and the SOCKS5 relay decides what the provider supports.
        builder.addAddress("fd00::2", 128)
        builder.addRoute("::", 0)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }
        // The Go core and the diagnostics must not be routed back into the
        // tunnel. The Go side also protects transport sockets explicitly.
        runCatching { builder.addDisallowedApplication(packageName) }

        return builder.establish()
            ?: throw IllegalStateException("Android refused to establish the VPN interface")
    }

    private suspend fun monitor(core: Client) {
        while (currentCoroutineContext().isActive && running) {
            delay(MONITOR_INTERVAL_MS)
            val traffic = updateTraffic(core) ?: continue
            if (VpnController.state.value is VpnState.Connected) {
                updateNotification(
                    getString(
                        R.string.notification_traffic,
                        formatTrafficBytes(traffic.uploadBytes),
                        formatTrafficBytes(traffic.downloadBytes),
                    ),
                )
            }
        }
    }

    /**
     * Applies a session snapshot pushed by the Go core. The listener is the
     * primary state source; the monitor only refreshes traffic counters.
     */
    private fun applySession(session: Session) {
        when (session.state) {
            Mobileapi.StateConnected -> {
                if (!tunReady) return
                sessionActive = true
                if (VpnController.state.value !is VpnState.Connected) {
                    VpnController.setState(
                        VpnState.Connected(
                            sessionId = session.getID().orEmpty(),
                            sinceMs = System.currentTimeMillis(),
                        ),
                    )
                    updateNotification(getString(R.string.notification_connected))
                }
            }

            Mobileapi.StateReconnecting -> {
                val detail = session.error
                VpnController.setState(
                    VpnState.Reconnecting(
                        if (detail.isNullOrBlank()) null else detail,
                    ),
                )
                updateNotification(detail?.takeIf { it.isNotBlank() }
                    ?: getString(R.string.notification_reconnecting))
            }

            Mobileapi.StateStopping -> VpnController.setState(VpnState.Stopping)

            Mobileapi.StateFailed -> {
                val detail = session.error
                VpnController.setState(
                    VpnState.Failed(
                        if (detail.isNullOrBlank()) "The tunnel failed" else detail,
                    ),
                )
                updateNotification(
                    detail?.takeIf { it.isNotBlank() }
                        ?: getString(R.string.notification_failed),
                )
                requestStop()
            }

            Mobileapi.StateIdle -> {
                if (running && sessionActive) {
                    VpnController.setState(
                        VpnState.Failed("The tunnel stopped unexpectedly"),
                    )
                    requestStop()
                }
            }
        }
    }

    private fun readTraffic(core: Client): TrafficStats? =
        runCatching {
            val stats = core.stats()
            TrafficStats(stats.uploadBytes, stats.downloadBytes)
        }.getOrNull()

    private fun updateTraffic(core: Client): TrafficStats? {
        val current = readTraffic(core) ?: return null
        val baseline = trafficBaseline ?: current.also { trafficBaseline = it }
        val stats = TrafficStats(
            uploadBytes = (current.uploadBytes - baseline.uploadBytes).coerceAtLeast(0),
            downloadBytes = (current.downloadBytes - baseline.downloadBytes).coerceAtLeast(0),
        )
        VpnController.setTraffic(stats.uploadBytes, stats.downloadBytes)
        return stats
    }

    private fun requestStop() {
        if (!running && client == null && descriptor == null) {
            if (VpnController.state.value !is VpnState.Failed) {
                VpnController.setState(VpnState.Idle)
            }
            stopSelf()
            return
        }
        running = false
        monitorJob?.cancel()
        monitorJob = null
        // Preserve a terminal failure for the UI. Cleanup already keeps the
        // Failed state instead of replacing it with Idle.
        if (VpnController.state.value !is VpnState.Failed) {
            VpnController.setState(VpnState.Stopping)
        }
        scope.launch { cleanup() }
    }

    private suspend fun cleanup() {
        if (!cleanupStarted.compareAndSet(false, true)) return

        val core = client
        client = null

        runCatching { core?.stopTun2Socks() }
            .onFailure { VpnController.log("stopTun2Socks: ${it.message}") }
        runCatching { core?.disconnect() }
            .onFailure { VpnController.log("disconnect: ${it.message}") }
        runCatching { core?.setSessionListener(null) }

        descriptor?.let { pfd ->
            runCatching { pfd.close() }
                .onFailure { VpnController.log("close TUN: ${it.message}") }
        }
        descriptor = null
        trafficBaseline = null
        tunReady = false
        sessionActive = false

        if (VpnController.state.value !is VpnState.Failed) {
            VpnController.setState(VpnState.Idle)
        }
        withContext(Dispatchers.Main) {
            stopForegroundCompat()
            stopSelf()
        }
    }

    private fun failCleanup(core: Client?) {
        scope.launch {
            if (!cleanupStarted.compareAndSet(false, true)) return@launch
            if (core != null) {
                runCatching { core.stopTun2Socks() }
                runCatching { core.disconnect() }
                runCatching { core.setSessionListener(null) }
            }
            descriptor?.let { runCatching { it.close() } }
            descriptor = null
            trafficBaseline = null
            tunReady = false
            sessionActive = false
            if (client === core) client = null
            withContext(Dispatchers.Main) {
                stopForegroundCompat()
                stopSelf()
            }
        }
    }

    private fun createNotificationChannel() {
        val channel = NotificationChannel(
            CHANNEL_ID,
            getString(R.string.notification_channel_name),
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = getString(R.string.notification_channel_description)
            setShowBadge(false)
        }
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }

    private fun buildNotification(text: String): Notification {
        val contentIntent = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val stopIntent = PendingIntent.getService(
            this,
            1,
            Intent(this, OpenRtcVpnService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(text)
            .setContentIntent(contentIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .addAction(
                R.drawable.ic_notification,
                getString(R.string.notification_disconnect),
                stopIntent,
            )
            .build()
    }

    private fun startForegroundCompat(text: String): Boolean {
        val notification = buildNotification(text)
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
            0
        }
        return runCatching {
            ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, type)
        }.onFailure {
            VpnController.log("startForeground: ${it.message}")
        }.isSuccess
    }

    private fun updateNotification(text: String) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) != PackageManager.PERMISSION_GRANTED
        ) {
            // The foreground notification is still shown by the system, but
            // updating it requires the runtime notification permission.
            return
        }
        runCatching {
            NotificationManagerCompat.from(this).notify(NOTIFICATION_ID, buildNotification(text))
        }
    }

    private fun stopForegroundCompat() {
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
    }

    private fun AppConfig.toCoreConfig(): CoreConfig = CoreConfig().apply {
        provider = this@toCoreConfig.provider
        transport = this@toCoreConfig.transport
        endpoint = this@toCoreConfig.endpoint
        keyHex = this@toCoreConfig.keyHex
        deviceID = this@toCoreConfig.deviceId
        channelID = this@toCoreConfig.channelId
        providerToken = this@toCoreConfig.providerToken
        setDNS(this@toCoreConfig.dns)
        setSOCKSHost("127.0.0.1")
        setSOCKSPort(this@toCoreConfig.socksPort.toLong())
        setSOCKSUser(this@toCoreConfig.socksUser)
        setSOCKSPassword(this@toCoreConfig.socksPassword)
        engineName = this@toCoreConfig.engineName
        setEngineURL(this@toCoreConfig.engineUrl)
        engineToken = this@toCoreConfig.engineToken
        failoverRooms = this@toCoreConfig.failoverRooms
        reconnect = this@toCoreConfig.reconnect
        timeoutMS = this@toCoreConfig.timeoutMs
    }

    companion object {
        const val ACTION_START = "com.leadrider.openrtc.START"
        const val ACTION_STOP = "com.leadrider.openrtc.STOP"
        const val EXTRA_CONFIG = "config"

        private const val CHANNEL_ID = "openrtc.vpn"
        private const val NOTIFICATION_ID = 1001
        private const val MONITOR_INTERVAL_MS = 1000L
    }
}
