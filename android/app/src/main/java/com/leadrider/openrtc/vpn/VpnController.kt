package com.leadrider.openrtc.vpn

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import com.leadrider.openrtc.data.AppConfig
import com.leadrider.openrtc.data.ConfigStore
import com.leadrider.openrtc.data.TrafficStats
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

sealed interface VpnState {
    data object Idle : VpnState
    data object Connecting : VpnState
    data class Connected(val sessionId: String, val sinceMs: Long) : VpnState
    data class Reconnecting(val detail: String?) : VpnState
    data object Stopping : VpnState
    data class Failed(val message: String) : VpnState

    val isActive: Boolean
        get() = this is Connecting || this is Connected ||
            this is Reconnecting || this is Stopping
}

/** Process-wide state and log sink shared by the service, the UI and the notification. */
object VpnController {
    private val _state = MutableStateFlow<VpnState>(VpnState.Idle)
    val state: StateFlow<VpnState> = _state.asStateFlow()

    private val _logs = MutableStateFlow<List<String>>(emptyList())
    val logs: StateFlow<List<String>> = _logs.asStateFlow()

    private val _traffic = MutableStateFlow(TrafficStats())
    val traffic: StateFlow<TrafficStats> = _traffic.asStateFlow()

    private val timeFormat = SimpleDateFormat("HH:mm:ss", Locale.US)
    private val logLock = Any()

    fun log(message: String) {
        synchronized(logLock) {
            val line = "${timeFormat.format(Date())}  $message"
            _logs.value = (_logs.value + line).takeLast(MAX_LOG_LINES)
        }
    }

    fun setState(state: VpnState) {
        _state.value = state
        when (state) {
            VpnState.Idle -> log("state: idle")
            VpnState.Connecting -> log("state: connecting")
            VpnState.Stopping -> log("state: stopping")
            is VpnState.Connected -> log("state: connected (${state.sessionId})")
            is VpnState.Reconnecting -> log("state: reconnecting ${state.detail.orEmpty()}".trim())
            is VpnState.Failed -> log("state: failed: ${state.message}")
        }
    }

    fun start(context: Context, config: AppConfig) {
        val problem = config.validate()
        if (problem != null) {
            setState(VpnState.Failed(problem))
            return
        }

        ConfigStore(context).save(config)
        _traffic.value = TrafficStats()
        setState(VpnState.Connecting)
        val intent = Intent(context, OpenRtcVpnService::class.java)
            .setAction(OpenRtcVpnService.ACTION_START)
            .putExtra(OpenRtcVpnService.EXTRA_CONFIG, config.toJson())
        try {
            ContextCompat.startForegroundService(context, intent)
        } catch (error: Exception) {
            log("could not start the VPN service: ${error.message}")
            setState(VpnState.Failed(error.message ?: "Could not start the VPN service"))
        }
    }

    fun stop(context: Context) {
        if (_state.value is VpnState.Idle) return
        setState(VpnState.Stopping)
        val intent = Intent(context, OpenRtcVpnService::class.java)
            .setAction(OpenRtcVpnService.ACTION_STOP)
        try {
            context.startService(intent)
        } catch (error: Exception) {
            log("could not deliver the stop request: ${error.message}")
            setState(VpnState.Idle)
        }
    }

    fun clearLogs() {
        _logs.value = emptyList()
    }

    fun setTraffic(uploadBytes: Long, downloadBytes: Long) {
        _traffic.value = TrafficStats(
            uploadBytes = uploadBytes.coerceAtLeast(0),
            downloadBytes = downloadBytes.coerceAtLeast(0),
        )
    }

    fun clearTraffic() {
        _traffic.value = TrafficStats()
    }

    private const val MAX_LOG_LINES = 300
}
