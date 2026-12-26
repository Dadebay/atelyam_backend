package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

const otpReminderInterval = time.Hour

// remindUnsentOTPs tells the phone that sends login codes that some are still
// unsent. The OTP app itself has no push support, so the reminder goes to the
// Atelýam app on the same Android phone.
func (s *server) remindUnsentOTPs(ctx context.Context, client *fcmClient) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	// Only the newest code of each phone counts, and only for a day: nobody is
	// waiting for older ones. Two minutes leaves the normal flow time to send.
	var unsent int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM (
			SELECT DISTINCT ON (region,phone) created,send,validate FROM (
				SELECT 'TM' AS region,id,phone,created,send,validate FROM mobile_otps
				WHERE phone ~ '^[0-9]{8}$' AND created>now()-interval '1 day'
				UNION ALL
				SELECT 'UZ',id,phone,created,send,validate FROM mobile_uzotps
				WHERE phone ~ '^[0-9]{9}$' AND created>now()-interval '1 day'
			) codes ORDER BY region,phone,created DESC,id DESC
		) latest WHERE NOT send AND NOT validate AND created<now()-interval '2 minutes'`).Scan(&unsent); err != nil {
		return err
	}
	if unsent == 0 {
		return nil
	}
	rows, err := s.db.Query(ctx, `SELECT DISTINCT d.device FROM notifications_devices d
		JOIN mobile_account a ON a.id=d.account_id JOIN auth_user u ON u.id=a.user_id
		WHERE u.username=$1 AND u.is_active AND d.platform='android' AND d.device<>''`,
		env("OTP_REMINDER_USERNAME", "62990344"))
	if err != nil {
		return err
	}
	defer rows.Close()
	var tokens []string
	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err != nil {
			return err
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(tokens) == 0 {
		return fmt.Errorf("%d unsent codes but no registered phone", unsent)
	}
	accessToken, err := client.accessToken(ctx)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("%d OTP kodu gönderilmedi", unsent)
	body := "ATELYAM OTP uygulamasını aç. Bekleyen kodlar gönderilir; gitmeyenleri listeden tekrar gönder."
	sent := 0
	for _, token := range tokens {
		if err := client.send(ctx, accessToken, token, title, body); err != nil {
			log.Printf("OTP reminder: %v", err)
			continue
		}
		sent++
	}
	log.Printf("OTP reminder: %d unsent codes, %d of %d phones notified", unsent, sent, len(tokens))
	return nil
}

func (s *server) runOTPReminders() {
	for range time.Tick(otpReminderInterval) {
		client, err := loadFCMClient(env("FCM_CREDENTIAL_FILE", "/run/fcm/atelyam.json"))
		if err == nil {
			err = s.remindUnsentOTPs(context.Background(), client)
		}
		if err != nil {
			log.Printf("OTP reminder: %v", err)
		}
	}
}
