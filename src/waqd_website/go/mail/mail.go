// Package mail provides email sending via SMTP.
package mail

import (
	"fmt"
	"net/smtp"
	"os"
	"strconv"
)

// Config holds SMTP connection settings read from environment variables.
type Config struct {
	Server   string
	Login    string
	Password string
	Port     int
	Sender   string
}

// ConfigFromEnv reads mail configuration from environment variables,
// mirroring the Python mail.py defaults.
func ConfigFromEnv() Config {
	port, err := strconv.Atoi(os.Getenv("WAQD_EMAIL_PORT"))
	if err != nil || port == 0 {
		port = 587
	}
	return Config{
		Server:   os.Getenv("WAQD_EMAIL_SERVER"),
		Login:    os.Getenv("WAQD_EMAIL_LOGIN"),
		Password: os.Getenv("WAQD_EMAIL_PASSWORD"),
		Port:     port,
		Sender:   "noreply@waqd.de",
	}
}

// Sender is a function that sends a plain-text email.
// Returns true if the SMTP server accepted the message.
type Sender func(receiverEmail, subject, body string) bool

// NewSender creates a Sender from the given config.
// If the config is incomplete (no server/login/password), the returned
// sender logs the refusal and returns false, mirroring the Python behavior.
func NewSender(config Config) Sender {
	return func(receiverEmail, subject, body string) bool {
		if config.Server == "" || config.Login == "" || config.Password == "" {
			fmt.Printf("mail: email delivery not configured; refusing to send to %s\n", receiverEmail)
			return false
		}

		message := buildPlainMessage(config.Sender, receiverEmail, subject, body)
		auth := smtp.PlainAuth("", config.Login, config.Password, config.Server)
		address := config.Server + ":" + strconv.Itoa(config.Port)

		err := smtp.SendMail(address, auth, config.Sender, []string{receiverEmail}, message)
		if err != nil {
			fmt.Printf("mail: failed to send to %s: %v\n", receiverEmail, err)
			return false
		}
		return true
	}
}

// buildPlainMessage composes a plain-text MIME message.
// No multipart or attachments — just headers and a text body.
func buildPlainMessage(senderEmail, receiverEmail, subject, body string) []byte {
	headers := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\n"+
			"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n",
		senderEmail, receiverEmail, subject)
	return []byte(headers + body)
}

// SendResetEmail sends a password reset link.
func SendResetEmail(send Sender, receiverEmail, resetURL string) bool {
	body := fmt.Sprintf(
		"You requested a password reset for your WAQD account.\n\n"+
			"Click the link below to set a new password (valid for 30 minutes):\n"+
			"%s\n\n"+
			"If you did not request this, you can safely ignore this email.",
		resetURL)
	return send(receiverEmail, "WAQD Password Reset", body)
}

// SendVerificationEmail sends an email verification link.
func SendVerificationEmail(send Sender, receiverEmail, verificationURL string) bool {
	body := fmt.Sprintf(
		"Please verify your WAQD account by clicking the link below (valid for 30 minutes):\n\n"+
			"%s\n\n"+
			"If you did not create this account, you can safely ignore this email.",
		verificationURL)
	return send(receiverEmail, "WAQD Email Verification", body)
}

// SendPasswordChangeEmail notifies a user that their password was changed.
func SendPasswordChangeEmail(send Sender, receiverEmail, username string) bool {
	body := fmt.Sprintf(
		"Hi %s,\n\n"+
			"Your WAQD account password was recently changed.\n\n"+
			"If you did not make this change, please contact support immediately.",
		username)
	return send(receiverEmail, "WAQD Password Changed", body)
}

// SendEmailChangeEmail notifies a user that their email address was changed.
func SendEmailChangeEmail(send Sender, receiverEmail, username, newEmail string) bool {
	body := fmt.Sprintf(
		"Hi %s,\n\n"+
			"Your WAQD account email address was changed to: %s\n\n"+
			"If you did not make this change, please contact support immediately.",
		username, newEmail)
	return send(receiverEmail, "WAQD Email Changed", body)
}

// SendUsernameChangeEmail notifies a user that their username was changed.
func SendUsernameChangeEmail(send Sender, receiverEmail, oldUsername, newUsername string) bool {
	body := fmt.Sprintf(
		"Hi %s,\n\n"+
			"Your WAQD account username was changed from %s to %s.\n\n"+
			"If you did not make this change, please contact support immediately.",
		newUsername, oldUsername, newUsername)
	return send(receiverEmail, "WAQD Username Changed", body)
}
