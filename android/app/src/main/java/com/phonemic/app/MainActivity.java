package com.phonemic.app;

import android.Manifest;
import android.app.Activity;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.os.Bundle;
import android.text.InputType;
import android.view.WindowManager;
import android.widget.*;

public class MainActivity extends Activity {
    private static final int RATE = 48000;
    private EditText ip, pin;
    private Button button;
    private TextView status;
    private volatile Thread worker;
    private volatile boolean muted;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        SharedPreferences prefs = getPreferences(MODE_PRIVATE);
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(48, 96, 48, 48);
        ip = field("পিসির IP (যেমন 192.168.0.105)", InputType.TYPE_CLASS_PHONE);
        ip.setText(prefs.getString("ip", ""));
        pin = field("PIN", InputType.TYPE_CLASS_NUMBER);
        button = new Button(this);
        button.setText("চালু করুন");
        CheckBox mute = new CheckBox(this);
        mute.setText("মিউট");
        mute.setOnCheckedChangeListener((v, on) -> muted = on);
        status = new TextView(this);
        status.setTextSize(18);
        box.addView(ip);
        box.addView(pin);
        box.addView(button);
        box.addView(mute);
        box.addView(status);
        setContentView(box);
        button.setOnClickListener(v -> {
            if (worker != null) stop("বন্ধ আছে");
            else if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED)
                requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, 1);
            else start();
        });
    }

    private EditText field(String hint, int type) {
        EditText e = new EditText(this);
        e.setHint(hint);
        e.setInputType(type);
        return e;
    }

    @Override
    public void onRequestPermissionsResult(int code, String[] names, int[] results) {
        if (results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED) start();
        else status.setText("মাইকের অনুমতি দরকার");
    }

    private void start() {
        String host = ip.getText().toString().trim();
        String code = pin.getText().toString().trim();
        if (host.isEmpty() || code.isEmpty()) {
            status.setText("IP ও PIN লিখুন");
            return;
        }
        getPreferences(MODE_PRIVATE).edit().putString("ip", host).apply();
        button.setText("বন্ধ করুন");
        status.setText("সংযোগ হচ্ছে...");
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        worker = new Thread(() -> stream(host, code));
        worker.start();
    }

    private void stream(String host, String code) {
        Thread me = Thread.currentThread();
        SharedPreferences prefs = getPreferences(MODE_PRIVATE);
        AudioRecord rec = null;
        String end = "বন্ধ আছে";
        try (MicClient client = new MicClient(host, 8443, prefs.getString("cert:" + host, null))) {
            String reply = client.login(code, RATE);
            if (!reply.equals("OK")) throw new Exception(reply);
            prefs.edit().putString("cert:" + host, client.fingerprint).apply();
            int min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
            rec = new AudioRecord(MediaRecorder.AudioSource.VOICE_COMMUNICATION, RATE,
                    AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, Math.max(min, 7680));
            rec.startRecording();
            show(me, "সংযুক্ত — কথা বলুন");
            byte[] chunk = new byte[1920];
            while (worker == me) {
                int n = rec.read(chunk, 0, chunk.length);
                if (n <= 0) throw new Exception("মাইক পড়া যাচ্ছে না");
                if (muted) java.util.Arrays.fill(chunk, (byte) 0);
                client.sendAudio(chunk, n);
            }
        } catch (Exception e) {
            end = "সমস্যা: " + e.getMessage();
        } finally {
            if (rec != null) rec.release();
        }
        String message = end;
        runOnUiThread(() -> { if (worker == me) stop(message); });
    }

    private void show(Thread from, String message) {
        runOnUiThread(() -> { if (worker == from) status.setText(message); });
    }

    private void stop(String message) {
        worker = null;
        button.setText("চালু করুন");
        status.setText(message);
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    }

    @Override
    protected void onStop() {
        super.onStop();
        if (worker != null) stop("অ্যাপ আড়ালে যাওয়ায় বন্ধ হয়েছে");
    }
}
