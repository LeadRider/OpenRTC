import com.leadrider.openrtc.mobileapi.Client;
import com.leadrider.openrtc.mobileapi.Config;
import com.leadrider.openrtc.mobileapi.Mobileapi;
import com.leadrider.openrtc.mobileapi.ProbeConfig;
import com.leadrider.openrtc.mobileapi.ProbeResult;
import com.leadrider.openrtc.mobileapi.Protector;
import com.leadrider.openrtc.mobileapi.Session;

/**
 * Compile-time check of the generated gomobile API.
 *
 * The build script compiles this file against the AAR classes. It does not run
 * the client because there is no Android runtime in the build environment.
 */
public final class Smoke {
    private Smoke() {}

    public static void main(String[] args) throws Exception {
        Client client = Mobileapi.newClient();
        client.setProtector(new Protector() {
            @Override
            public boolean protect(long fd) {
                return true;
            }
        });

        Config config = new Config();
        config.setProvider("jitsi");
        config.setTransport("vp8channel");
        config.setEndpoint("https://example.test/room");
        config.setKeyHex("key");
        config.setFailoverRooms("room-2\nroom-3");
        config.setReconnect(true);
        config.setTimeoutMS(15000);

        Session session = client.snapshot();
        if (session == null || !Mobileapi.StateIdle.equals(session.getState())) {
            throw new IllegalStateException("unexpected initial state");
        }

        ProbeConfig probe = new ProbeConfig();
        probe.setProvider("jitsi");
        probe.setTransport("vp8channel");
        probe.setRoom("https://example.test/room");
        probe.setKeyHex("key");

        client.disconnect();
        System.out.println(config.getProvider() + " " + probe.getRoom());
    }

    // Referenced only by the compiler. Every generated member must exist,
    // otherwise gomobile skipped part of the Go API.
    @SuppressWarnings("unused")
    private static void apiSurface(
            Client client, Config config, ProbeConfig probe, Session session, ProbeResult result)
            throws Exception {
        config.getProvider();
        config.setProvider("provider");
        config.getTransport();
        config.setTransport("transport");
        config.getEndpoint();
        config.setEndpoint("endpoint");
        config.getKeyHex();
        config.setKeyHex("key");
        config.getDeviceID();
        config.setDeviceID("device");
        config.getChannelID();
        config.setChannelID("channel");
        config.getProviderToken();
        config.setProviderToken("token");
        config.getDNS();
        config.setDNS("dns");
        config.getSOCKSHost();
        config.setSOCKSHost("host");
        config.getSOCKSPort();
        config.setSOCKSPort(1080);
        config.getSOCKSUser();
        config.setSOCKSUser("user");
        config.getSOCKSPassword();
        config.setSOCKSPassword("password");
        config.getEngineName();
        config.setEngineName("engine");
        config.getEngineURL();
        config.setEngineURL("url");
        config.getEngineToken();
        config.setEngineToken("token");
        config.getFailoverRooms();
        config.setFailoverRooms("rooms");
        config.getReconnect();
        config.setReconnect(true);
        config.getTimeoutMS();
        config.setTimeoutMS(1000);

        probe.getProvider();
        probe.setProvider("provider");
        probe.getTransport();
        probe.setTransport("transport");
        probe.getRoom();
        probe.setRoom("room");
        probe.getDeviceID();
        probe.setDeviceID("device");
        probe.getKeyHex();
        probe.setKeyHex("key");
        probe.getProviderToken();
        probe.setProviderToken("token");
        probe.getChannelID();
        probe.setChannelID("channel");
        probe.getDNS();
        probe.setDNS("dns");
        probe.getSOCKSPort();
        probe.setSOCKSPort(1080);
        probe.getTimeoutMS();
        probe.setTimeoutMS(1000);
        probe.getVP8FPS();
        probe.setVP8FPS(30);
        probe.getVP8BatchSize();
        probe.setVP8BatchSize(64);
        probe.getPingURL();
        probe.setPingURL("url");

        session.getID();
        session.setID("id");
        session.getState();
        session.setState("state");
        session.getStartedAtMS();
        session.setStartedAtMS(1);
        session.getUpdatedAtMS();
        session.setUpdatedAtMS(2);
        session.getError();
        session.setError("error");
        session.getWarnings();
        session.setWarnings("warnings");

        result.getProvider();
        result.setProvider("provider");
        result.getTransport();
        result.setTransport("transport");
        result.getLatencyMS();
        result.setLatencyMS(10);

        client.setProtector(null);
        client.connect(config);
        client.disconnect();
        client.snapshot();
        client.check(probe);
        client.ping(probe);

        String states = Mobileapi.StateIdle
                + Mobileapi.StatePreparing
                + Mobileapi.StateConnecting
                + Mobileapi.StateConnected
                + Mobileapi.StateReconnecting
                + Mobileapi.StateStopping
                + Mobileapi.StateFailed;
    }
}
