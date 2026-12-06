package com.leadrider.openrtc.data

import org.json.JSONObject

/**
 * User-visible session configuration. It mirrors mobileapi.Config one field at
 * a time so the UI never has to know about gomobile setters.
 */
data class AppConfig(
    val provider: String = "jitsi",
    val transport: String = "vp8channel",
    val endpoint: String = "",
    val keyHex: String = "",
    val deviceId: String = "",
    val channelId: String = "",
    val providerToken: String = "",
    val dns: String = "1.1.1.1:53",
    val socksPort: Int = 1080,
    val socksUser: String = "",
    val socksPassword: String = "",
    val engineName: String = "",
    val engineUrl: String = "",
    val engineToken: String = "",
    val failoverRooms: String = "",
    val reconnect: Boolean = true,
    val timeoutMs: Long = 20_000,
    val mtu: Int = 1500,
) {
    /** The DNS host Android should hand to applications. */
    fun dnsHost(): String {
        val value = dns.trim()
        if (value.startsWith("[")) {
            val end = value.indexOf(']')
            if (end > 0) return value.substring(1, end)
        }
        val colon = value.lastIndexOf(':')
        if (colon > 0 && value.indexOf(':') == colon) {
            return value.substring(0, colon)
        }
        return value
    }

    fun socksEndpoint(): String = "127.0.0.1:$socksPort"

    /** Returns a human-readable validation error, or null when valid. */
    fun validate(): String? {
        if (provider.isBlank()) return "Choose a provider"
        if (transport.isBlank()) return "Choose a transport"
        if (keyHex.length != 64 || keyHex.any { it.digitToIntOrNull(16) == null }) {
            return "The tunnel key must be 64 hexadecimal characters"
        }
        if (provider != "none" && endpoint.isBlank()) {
            return "Enter a provider room or URL"
        }
        if (dnsHost().isBlank()) return "Enter a DNS server"
        if (socksPort !in 0..65535) return "SOCKS port must be between 0 and 65535"
        if (mtu !in 576..9000) return "MTU must be between 576 and 9000"
        if (timeoutMs !in 1_000..120_000) return "Timeout must be between 1 and 120 seconds"
        if (socksUser.length > 255 || socksPassword.length > 255) {
            return "SOCKS credentials must not exceed 255 characters"
        }
        return null
    }

    fun toJson(): String = JSONObject().apply {
        put("provider", provider)
        put("transport", transport)
        put("endpoint", endpoint)
        put("keyHex", keyHex)
        put("deviceId", deviceId)
        put("channelId", channelId)
        put("providerToken", providerToken)
        put("dns", dns)
        put("socksPort", socksPort)
        put("socksUser", socksUser)
        put("socksPassword", socksPassword)
        put("engineName", engineName)
        put("engineUrl", engineUrl)
        put("engineToken", engineToken)
        put("failoverRooms", failoverRooms)
        put("reconnect", reconnect)
        put("timeoutMs", timeoutMs)
        put("mtu", mtu)
    }.toString()

    companion object {
        val PROVIDERS = listOf(
            "jitsi",
            "telemost",
            "wbstream",
            "salutejazz",
            "vkcalls",
            "mtslink",
            "dion",
            "ktalk",
            "max",
            "none",
        )

        val TRANSPORTS = listOf(
            "datachannel",
            "vp8channel",
            "seichannel",
            "videochannel",
        )

        fun fromJson(text: String): AppConfig {
            val json = JSONObject(text)
            val defaults = AppConfig()
            return AppConfig(
                provider = json.optString("provider", defaults.provider),
                transport = json.optString("transport", defaults.transport),
                endpoint = json.optString("endpoint", defaults.endpoint),
                keyHex = json.optString("keyHex", defaults.keyHex),
                deviceId = json.optString("deviceId", defaults.deviceId),
                channelId = json.optString("channelId", defaults.channelId),
                providerToken = json.optString("providerToken", defaults.providerToken),
                dns = json.optString("dns", defaults.dns),
                socksPort = json.optInt("socksPort", defaults.socksPort),
                socksUser = json.optString("socksUser", defaults.socksUser),
                socksPassword = json.optString("socksPassword", defaults.socksPassword),
                engineName = json.optString("engineName", defaults.engineName),
                engineUrl = json.optString("engineUrl", defaults.engineUrl),
                engineToken = json.optString("engineToken", defaults.engineToken),
                failoverRooms = json.optString("failoverRooms", defaults.failoverRooms),
                reconnect = json.optBoolean("reconnect", defaults.reconnect),
                timeoutMs = json.optLong("timeoutMs", defaults.timeoutMs),
                mtu = json.optInt("mtu", defaults.mtu),
            )
        }
    }
}
