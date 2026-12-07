package com.leadrider.openrtc.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExposedDropdownMenuBox
import androidx.compose.material3.ExposedDropdownMenuDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.MenuAnchorType
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.leadrider.openrtc.ProbeUiState
import com.leadrider.openrtc.data.AppConfig
import com.leadrider.openrtc.data.TrafficStats
import com.leadrider.openrtc.data.formatTrafficBytes
import com.leadrider.openrtc.vpn.VpnState

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OpenRtcScreen(
    config: AppConfig,
    state: VpnState,
    logs: List<String>,
    traffic: TrafficStats,
    probe: ProbeUiState,
    onConfigChange: ((AppConfig) -> AppConfig) -> Unit,
    onConnect: () -> Unit,
    onDisconnect: () -> Unit,
    onCheck: () -> Unit,
    onPing: () -> Unit,
    onClearLogs: () -> Unit,
) {
    val enabled = !state.isActive
    var showKey by rememberSaveable { mutableStateOf(false) }
    var advanced by rememberSaveable { mutableStateOf(false) }

    Scaffold(
        topBar = {
            TopAppBar(title = { Text("OpenRTC") })
        },
    ) { padding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item { StatusCard(state, traffic) }

            item {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        onClick = { if (state.isActive) onDisconnect() else onConnect() },
                        modifier = Modifier.weight(1f),
                        enabled = state !is VpnState.Stopping,
                    ) {
                        Icon(
                            if (state.isActive) Icons.Default.Stop else Icons.Default.PlayArrow,
                            contentDescription = null,
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(if (state.isActive) "Disconnect" else "Connect")
                    }
                }
            }

            item {
                SectionCard("Connection") {
                    ChoiceField(
                        label = "Provider",
                        value = config.provider,
                        options = AppConfig.PROVIDERS,
                        enabled = enabled,
                        onValueChange = { value ->
                            onConfigChange { it.copy(provider = value) }
                        },
                    )
                    ChoiceField(
                        label = "Transport",
                        value = config.transport,
                        options = AppConfig.TRANSPORTS,
                        enabled = enabled,
                        onValueChange = { value ->
                            onConfigChange { it.copy(transport = value) }
                        },
                    )
                    OutlinedTextField(
                        value = config.endpoint,
                        onValueChange = { value ->
                            onConfigChange { it.copy(endpoint = value) }
                        },
                        label = { Text("Room or URL") },
                        singleLine = true,
                        enabled = enabled,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = config.keyHex,
                        onValueChange = { value ->
                            onConfigChange { it.copy(keyHex = value.trim()) }
                        },
                        label = { Text("Tunnel key (64 hex characters)") },
                        singleLine = true,
                        enabled = enabled,
                        visualTransformation = if (showKey) {
                            VisualTransformation.None
                        } else {
                            PasswordVisualTransformation()
                        },
                        trailingIcon = {
                            IconButton(onClick = { showKey = !showKey }) {
                                Icon(
                                    if (showKey) {
                                        Icons.Default.VisibilityOff
                                    } else {
                                        Icons.Default.Visibility
                                    },
                                    contentDescription = if (showKey) "Hide key" else "Show key",
                                )
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = config.dns,
                            onValueChange = { value ->
                                onConfigChange { it.copy(dns = value) }
                            },
                            label = { Text("DNS") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.weight(1f),
                        )
                        OutlinedTextField(
                            value = config.socksPort.toString(),
                            onValueChange = { value ->
                                val port = value.toIntOrNull()
                                if (port != null || value.isEmpty()) {
                                    onConfigChange {
                                        it.copy(socksPort = port ?: 0)
                                    }
                                }
                            },
                            label = { Text("SOCKS port (0 = auto)") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.width(130.dp),
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("Automatic reconnect")
                            Text(
                                "Restart a stopped transport with bounded backoff",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Switch(
                            checked = config.reconnect,
                            onCheckedChange = { value ->
                                onConfigChange { it.copy(reconnect = value) }
                            },
                            enabled = enabled,
                        )
                    }
                }
            }

            item {
                SectionCard("Diagnostics") {
                    Text(
                        "Check measures RTC startup latency. Ping measures HTTP " +
                            "latency through an isolated temporary tunnel.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = onCheck,
                            enabled = enabled && !probe.running,
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Default.Speed, contentDescription = null)
                            Spacer(Modifier.width(6.dp))
                            Text("Check")
                        }
                        OutlinedButton(
                            onClick = onPing,
                            enabled = enabled && !probe.running,
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Default.Refresh, contentDescription = null)
                            Spacer(Modifier.width(6.dp))
                            Text("Ping")
                        }
                    }
                    when {
                        probe.running -> Row(verticalAlignment = Alignment.CenterVertically) {
                            CircularProgressIndicator(modifier = Modifier.height(18.dp))
                            Spacer(Modifier.width(8.dp))
                            Text("Running isolated diagnostic…")
                        }

                        probe.error != null -> Text(
                            probe.error,
                            color = MaterialTheme.colorScheme.error,
                        )

                        probe.result != null -> Row(
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Default.CheckCircle,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                            )
                            Spacer(Modifier.width(8.dp))
                            Text(probe.result)
                        }
                    }
                }
            }

            item {
                TextButton(onClick = { advanced = !advanced }) {
                    Icon(
                        if (advanced) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                        contentDescription = null,
                    )
                    Spacer(Modifier.width(6.dp))
                    Text("Advanced settings")
                }
            }

            if (advanced) {
                item {
                    SectionCard("Advanced") {
                        OutlinedTextField(
                            value = config.failoverRooms,
                            onValueChange = { value ->
                                onConfigChange { it.copy(failoverRooms = value) }
                            },
                            label = { Text("Failover rooms (one per line)") },
                            minLines = 2,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(
                                value = config.timeoutMs.toString(),
                                onValueChange = { value ->
                                    val timeout = value.toLongOrNull()
                                    if (timeout != null || value.isEmpty()) {
                                        onConfigChange {
                                            it.copy(timeoutMs = timeout ?: 0)
                                        }
                                    }
                                },
                                label = { Text("Timeout (ms)") },
                                singleLine = true,
                                enabled = enabled,
                                modifier = Modifier.weight(1f),
                            )
                            OutlinedTextField(
                                value = config.mtu.toString(),
                                onValueChange = { value ->
                                    val mtu = value.toIntOrNull()
                                    if (mtu != null || value.isEmpty()) {
                                        onConfigChange { it.copy(mtu = mtu ?: 0) }
                                    }
                                },
                                label = { Text("MTU") },
                                singleLine = true,
                                enabled = enabled,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        OutlinedTextField(
                            value = config.deviceId,
                            onValueChange = { value ->
                                onConfigChange { it.copy(deviceId = value) }
                            },
                            label = { Text("Device ID (optional)") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.channelId,
                            onValueChange = { value ->
                                onConfigChange { it.copy(channelId = value) }
                            },
                            label = { Text("Channel ID (optional)") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.providerToken,
                            onValueChange = { value ->
                                onConfigChange { it.copy(providerToken = value) }
                            },
                            label = { Text("Provider token (optional)") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.socksUser,
                            onValueChange = { value ->
                                onConfigChange { it.copy(socksUser = value) }
                            },
                            label = { Text("SOCKS user (optional)") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.socksPassword,
                            onValueChange = { value ->
                                onConfigChange { it.copy(socksPassword = value) }
                            },
                            label = { Text("SOCKS password (optional)") },
                            singleLine = true,
                            enabled = enabled,
                            visualTransformation = PasswordVisualTransformation(),
                            modifier = Modifier.fillMaxWidth(),
                        )
                        HorizontalDivider()
                        Text(
                            "Direct engine (provider \"none\")",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        OutlinedTextField(
                            value = config.engineName,
                            onValueChange = { value ->
                                onConfigChange { it.copy(engineName = value) }
                            },
                            label = { Text("Engine name") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.engineUrl,
                            onValueChange = { value ->
                                onConfigChange { it.copy(engineUrl = value) }
                            },
                            label = { Text("Engine URL") },
                            singleLine = true,
                            enabled = enabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = config.engineToken,
                            onValueChange = { value ->
                                onConfigChange { it.copy(engineToken = value) }
                            },
                            label = { Text("Engine token") },
                            singleLine = true,
                            enabled = enabled,
                            visualTransformation = PasswordVisualTransformation(),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }

            item {
                SectionCard("Log") {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("Session log", style = MaterialTheme.typography.titleSmall)
                        TextButton(onClick = onClearLogs) { Text("Clear") }
                    }
                    SelectionContainer {
                        Text(
                            text = if (logs.isEmpty()) {
                                "No events yet."
                            } else {
                                logs.takeLast(40).joinToString("\n")
                            },
                            fontFamily = FontFamily.Monospace,
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            item { Spacer(Modifier.height(24.dp)) }
        }
    }
}

@Composable
private fun StatusCard(state: VpnState, traffic: TrafficStats) {
    val color = when (state) {
        VpnState.Idle -> MaterialTheme.colorScheme.outline
        VpnState.Connecting -> MaterialTheme.colorScheme.tertiary
        is VpnState.Connected -> MaterialTheme.colorScheme.primary
        is VpnState.Reconnecting -> MaterialTheme.colorScheme.tertiary
        VpnState.Stopping -> MaterialTheme.colorScheme.outline
        is VpnState.Failed -> MaterialTheme.colorScheme.error
    }
    val title = when (state) {
        VpnState.Idle -> "Disconnected"
        VpnState.Connecting -> "Connecting…"
        is VpnState.Connected -> "Connected"
        is VpnState.Reconnecting -> "Reconnecting…"
        VpnState.Stopping -> "Stopping…"
        is VpnState.Failed -> "Failed"
    }
    val detail = when (state) {
        is VpnState.Connected -> "Session ${state.sessionId.ifBlank { "active" }}"
        is VpnState.Reconnecting -> state.detail ?: "Waiting for the transport"
        is VpnState.Failed -> state.message
        VpnState.Idle -> "Traffic leaves the device normally"
        VpnState.Connecting -> "Validating the configuration and joining the room"
        VpnState.Stopping -> "Closing the tunnel and releasing the interface"
    }

    Card(
        colors = CardDefaults.cardColors(containerColor = color.copy(alpha = 0.12f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(title, style = MaterialTheme.typography.headlineSmall, color = color)
            Text(detail, style = MaterialTheme.typography.bodyMedium)
            if (state.isActive || !traffic.isEmpty) {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(
                        "↑ ${formatTrafficBytes(traffic.uploadBytes)}",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    Text(
                        "↓ ${formatTrafficBytes(traffic.downloadBytes)}",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                }
            }
        }
    }
}

@Composable
private fun SectionCard(
    title: String,
    content: @Composable () -> Unit,
) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            content()
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChoiceField(
    label: String,
    value: String,
    options: List<String>,
    enabled: Boolean,
    onValueChange: (String) -> Unit,
) {
    var expanded by remember { mutableStateOf(false) }

    ExposedDropdownMenuBox(
        expanded = expanded,
        onExpandedChange = { if (enabled) expanded = !expanded },
    ) {
        OutlinedTextField(
            value = value,
            onValueChange = {},
            readOnly = true,
            label = { Text(label) },
            trailingIcon = {
                ExposedDropdownMenuDefaults.TrailingIcon(expanded = expanded)
            },
            enabled = enabled,
            modifier = Modifier
                .menuAnchor(MenuAnchorType.PrimaryNotEditable)
                .fillMaxWidth(),
        )
        ExposedDropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
        ) {
            options.forEach { option ->
                DropdownMenuItem(
                    text = { Text(option) },
                    onClick = {
                        onValueChange(option)
                        expanded = false
                    },
                )
            }
        }
    }
}
