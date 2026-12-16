
package com.orbit.expensetracker;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.provider.Telephony;
import android.telephony.SmsMessage;
import android.util.Log;

public class OrbitSmsReceiver extends BroadcastReceiver {

    private static final String TAG = "OrbitSmsReceiver";

    @Override
    public void onReceive(Context context, Intent intent) {
        if (intent == null ||
                !Telephony.Sms.Intents.SMS_RECEIVED_ACTION.equals(intent.getAction())) {
            return;
        }
        Log.i(TAG, "SMS broadcast received.");
        SmsMessage[] messages = Telephony.Sms.Intents.getMessagesFromIntent(intent);

        if (messages == null || messages.length == 0) {
            return;
        }

        StringBuilder combined = new StringBuilder();

        for (SmsMessage message : messages) {
            if (message != null && message.getMessageBody() != null) {
                combined.append(message.getMessageBody());
            }
        }

        String sms = combined.toString().trim();

        if (sms.isEmpty() || !isPossibleDebit(sms)) {
            Log.i(TAG, "SMS ignored by debit filter.");
            return;
        }

        Log.i(TAG, "Possible debit SMS detected.");

        BroadcastReceiver.PendingResult pending = goAsync();
        OrbitSmsForwarder.forward(context, sms, pending);

    }

    private boolean isPossibleDebit(String sms) {
        String text = sms.toLowerCase(java.util.Locale.ROOT);

        String[] ignored = {
                "otp", "one time password", "verification code",
                "credited to", "received from", "received in",
                "refund", "reversed", "declined", "failed",
                "request money", "has requested", "is due"
        };

        for (String word : ignored) {
            if (text.contains(word)) {
                return false;
            }
        }

        String[] debitWords = {
                "debited", "paid", "sent", "spent"
        };

        for (String word : debitWords) {
            if (text.matches("(?s).*\\b" + word + "\\b.*")) {
                return true;
            }
        }

        return false;
    }
}
