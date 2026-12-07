package com.leadrider.openrtc

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.leadrider.openrtc.data.AppConfig
import com.leadrider.openrtc.data.ConfigStore
import com.leadrider.openrtc.data.TrafficStats
import com.leadrider.openrtc.mobileapi.Mobileapi
import com.leadrider.openrtc.mobileapi.ProbeConfig
import com.leadrider.openrtc.vpn.VpnController
import com.leadrider.openrtc.vpn.VpnState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

data class ProbeUiState(
    val running: Boolean = false,
    val result: String? = null,
    val error: String? = null,
)

class MainViewModel(application: Application) : AndroidViewModel(application) {
    private val store = ConfigStore(application)

    private val _config = MutableStateFlow(store.load())
    val config: StateFlow<AppConfig> = _config.asStateFlow()

    val state: StateFlow<VpnState> = VpnController.state
    val logs: StateFlow<List<String>> = VpnController.logs
    val traffic: StateFlow<TrafficStats> = VpnController.traffic

    private val _probe = MutableStateFlow(ProbeUiState())
    val probe: StateFlow<ProbeUiState> = _probe.asStateFlow()

    fun update(transform: (AppConfig) -> AppConfig) {
        val next = transform(_config.value)
        _config.value = next
        store.save(next)
    }

    fun connect() {
        VpnController.start(getApplication(), _config.value)
    }

    fun disconnect() {
        VpnController.stop(getApplication())
    }

    fun onVpnPermissionDenied() {
        VpnController.setState(VpnState.Failed("VPN permission was not granted"))
    }

    fun clearLogs() {
        VpnController.clearLogs()
    }

    fun check() {
        runProbe(ping = false)
    }

    fun ping() {
        runProbe(ping = true)
    }

    private fun runProbe(ping: Boolean) {
        if (_probe.value.running) return
        val config = _config.value
        val problem = config.validate()
        if (problem != null) {
            _probe.value = ProbeUiState(error = problem)
            return
        }
        if (VpnController.state.value.isActive) {
            _probe.value = ProbeUiState(
                error = "Disconnect the VPN before running an isolated diagnostic",
            )
            return
        }

        _probe.value = ProbeUiState(running = true)
        viewModelScope.launch(Dispatchers.IO) {
            try {
                val client = Mobileapi.newClient()
                val probe = ProbeConfig().apply {
                    provider = config.provider
                    transport = config.transport
                    room = config.endpoint
                    deviceID = config.deviceId
                    keyHex = config.keyHex
                    providerToken = config.providerToken
                    channelID = config.channelId
                    setDNS(config.dns)
                    setSOCKSPort(config.socksPort.toLong())
                    timeoutMS = config.timeoutMs
                    setVP8FPS(30)
                    setVP8BatchSize(64)
                    if (ping) {
                        setPingURL(PING_URL)
                    }
                }

                val result = if (ping) client.ping(probe) else client.check(probe)
                _probe.value = ProbeUiState(
                    result = "${result.provider}/${result.transport}: " +
                        "${result.getLatencyMS()} ms",
                )
            } catch (error: Throwable) {
                _probe.value = ProbeUiState(
                    error = error.message ?: error.javaClass.simpleName,
                )
            }
        }
    }

    private companion object {
        const val PING_URL = "https://www.gstatic.com/generate_204"
    }
}
