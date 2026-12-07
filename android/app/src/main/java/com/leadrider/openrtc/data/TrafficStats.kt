package com.leadrider.openrtc.data

import java.util.Locale

/** Upload and download counters for the active tunnel session. */
data class TrafficStats(
    val uploadBytes: Long = 0,
    val downloadBytes: Long = 0,
) {
    val isEmpty: Boolean
        get() = uploadBytes <= 0 && downloadBytes <= 0
}

/** Formats a byte count with binary units for compact status display. */
fun formatTrafficBytes(bytes: Long): String {
    val value = bytes.coerceAtLeast(0)
    if (value < 1024) return "$value B"

    val units = arrayOf("KB", "MB", "GB", "TB")
    var amount = value / 1024.0
    var unit = 0
    while (amount >= 1024 && unit < units.lastIndex) {
        amount /= 1024
        unit++
    }
    return String.format(Locale.US, "%.1f %s", amount, units[unit])
}
