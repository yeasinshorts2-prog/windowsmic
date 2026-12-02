package com.phonemic.app;

import java.io.*;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import javax.net.ssl.*;

/** Minimal WebSocket client for the PhoneMic PC app. */
public class MicClient implements Closeable {
    private final SSLSocket socket;
    private final DataInputStream in;
    private final OutputStream out;
    private final SecureRandom random = new SecureRandom();
    /** SHA-256 of the certificate the PC presented. */
    public String fingerprint;

    /** pinned is the fingerprint saved from an earlier connection, or null on first use. */
    public MicClient(String host, int port, String pinned) throws Exception {
        X509TrustManager trust = new X509TrustManager() {
            public void checkClientTrusted(X509Certificate[] c, String a) throws CertificateException {
                throw new CertificateException("not supported");
            }
            public void checkServerTrusted(X509Certificate[] c, String a) throws CertificateException {
                try {
                    StringBuilder s = new StringBuilder();
                    for (byte b : MessageDigest.getInstance("SHA-256").digest(c[0].getEncoded()))
                        s.append(String.format("%02x", b));
                    fingerprint = s.toString();
                } catch (Exception e) {
                    throw new CertificateException(e);
                }
                if (pinned != null && !pinned.equals(fingerprint))
                    throw new CertificateException("PC certificate changed");
            }
            public X509Certificate[] getAcceptedIssuers() { return new X509Certificate[0]; }
        };
        SSLContext tls = SSLContext.getInstance("TLS");
        tls.init(null, new TrustManager[]{trust}, null);
        Socket raw = new Socket();
        raw.connect(new InetSocketAddress(host, port), 5000);
        socket = (SSLSocket) tls.getSocketFactory().createSocket(raw, host, port, true);
        socket.setSoTimeout(10000);
        socket.setTcpNoDelay(true);
        socket.startHandshake();
        in = new DataInputStream(new BufferedInputStream(socket.getInputStream()));
        out = socket.getOutputStream();
        String at = host + ":" + port;
        out.write(("GET /ws HTTP/1.1\r\nHost: " + at + "\r\nOrigin: https://" + at
                + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"
                + "Sec-WebSocket-Key: cGhvbmVtaWMtY2xpZW50IQ==\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
        String status = line();
        if (!status.contains(" 101 ")) throw new IOException(status);
        while (!line().isEmpty()) { }
    }

    private String line() throws IOException {
        StringBuilder s = new StringBuilder();
        for (int c; (c = in.read()) != '\n'; ) {
            if (c < 0 || s.length() > 1000) throw new IOException("bad response");
            if (c != '\r') s.append((char) c);
        }
        return s.toString();
    }

    /** Returns the PC's reply: OK, BADPIN, LOCKED, BUSY or AUDIOERR. */
    public String login(String pin, int rate) throws IOException {
        byte[] m = (pin + " " + rate).getBytes(StandardCharsets.US_ASCII);
        send(1, m, m.length);
        in.readByte();
        byte[] reply = new byte[in.readByte() & 0x7f];
        in.readFully(reply);
        return new String(reply, StandardCharsets.US_ASCII);
    }

    public void sendAudio(byte[] data, int length) throws IOException {
        send(2, data, length);
    }

    private void send(int op, byte[] data, int n) throws IOException {
        if (n > 65535) throw new IOException("frame too large");
        ByteArrayOutputStream f = new ByteArrayOutputStream(n + 8);
        f.write(0x80 | op);
        if (n < 126) {
            f.write(0x80 | n);
        } else {
            f.write(0x80 | 126);
            f.write(n >> 8);
            f.write(n);
        }
        byte[] mask = new byte[4];
        random.nextBytes(mask);
        f.write(mask);
        for (int i = 0; i < n; i++) f.write(data[i] ^ mask[i % 4]);
        out.write(f.toByteArray());
        out.flush();
    }

    @Override
    public void close() throws IOException {
        socket.close();
    }
}
