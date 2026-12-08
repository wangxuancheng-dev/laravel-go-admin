package sms

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ChannelName is the notification channel for alerts; its route is a [Route]
// and its message a [Message].
const ChannelName = "sms-gateway"

// Param is one template variable. Aliyun matches variables by Name; Tencent
// by position, so list them in the template's order.
type Param struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Message is a template and its variables. An empty Template on the
// notification channel means the alert template ([Config.AlertTemplate]).
type Message struct {
	Template string  `json:"template"`
	Params   []Param `json:"params"`
}

// Route is the number an alert goes to.
type Route struct {
	Phone string `json:"phone"`
}

// Notifiable receives alerts by SMS. Return the zero Route to skip the
// channel. On-demand sends name the route with
// notification.Routes{sms.ChannelName: route}.
type Notifiable interface {
	SMSRoute() Route
}

// Error is a refusal from a gateway, or a failure to reach it.
type Error struct {
	Provider string
	// Code is the gateway's own error code, empty when it couldn't be reached
	// or didn't answer in its own format.
	Code        string
	Description string
	permanent   bool
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("sms: %s: %s", e.Provider, e.Description)
	}

	return fmt.Sprintf("sms: %s: %s: %s", e.Provider, e.Code, e.Description)
}

// Permanent tells the notification queue not to retry a refusal that will
// only repeat, such as a wrong credential or an unapproved template.
func (e *Error) Permanent() bool { return e.permanent }

// ErrDisabled is returned by [Package.Send] while no gateway is configured.
var ErrDisabled = errors.New("sms: no gateway is configured: set SMS_DRIVER in Settings or env, with its credentials")

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// NormalizePhone returns phone in E.164 form, such as +8613800138000. Spaces,
// dashes, dots and parentheses are dropped, and a number without a country
// code gets the default one: 13800138000 and 138 0013 8000 are both
// +8613800138000. Uses the env snapshot; prefer [Package.NormalizePhoneContext]
// when a request context is available.
func (p *Package) NormalizePhone(phone string) (string, error) {
	return normalize(phone, p.cfg.DefaultCountry)
}

// NormalizePhoneContext is [Package.NormalizePhone] with ctx's effective config.
func (p *Package) NormalizePhoneContext(ctx context.Context, phone string) (string, error) {
	return normalize(phone, p.ConfigFor(ctx).DefaultCountry)
}

func normalize(phone, country string) (string, error) {
	cleaned := strings.Map(func(r rune) rune {
		if strings.ContainsRune(" -.()\u00a0", r) {
			return -1
		}
		return r
	}, phone)
	if rest, ok := strings.CutPrefix(cleaned, "00"); ok {
		cleaned = "+" + rest
	}
	if !strings.HasPrefix(cleaned, "+") {
		cleaned = "+" + country + strings.TrimPrefix(cleaned, "0")
	}
	if !e164.MatchString(cleaned) {
		return "", errors.New("Enter a phone number with its country code, such as +86 138 0013 8000.")
	}
	if strings.HasPrefix(cleaned, "+86") && len(cleaned) != 14 {
		return "", errors.New("A mainland China number has 11 digits.")
	}

	return cleaned, nil
}

// Send delivers message to phone, a number [Package.NormalizePhone] accepts,
// and returns once the gateway accepts it. A carrier may still refuse to
// deliver it: look in the gateway's console for that.
func (p *Package) Send(ctx context.Context, phone string, message Message) error {
	cfg := p.ConfigFor(ctx)
	if !cfg.Enabled() {
		return ErrDisabled
	}
	number, err := p.NormalizePhoneContext(ctx, phone)
	if err != nil {
		return err
	}
	if strings.TrimSpace(message.Template) == "" {
		return errors.New("sms: the message has no template")
	}

	switch cfg.Driver {
	case Tencent:
		return cfg.sendTencent(ctx, number, message)
	case Twilio:
		return cfg.sendTwilio(ctx, number, message)
	}

	return cfg.sendAliyun(ctx, number, message)
}

// SendCode texts a verification code with the code template.
func (p *Package) SendCode(ctx context.Context, phone, code string) error {
	return p.Send(ctx, phone, Message{Template: p.ConfigFor(ctx).CodeTemplate, Params: []Param{{Name: "code", Value: code}}})
}

// Alert builds an alert for the notification channel: its title and body fill
// the alert template's two variables. Aliyun and Tencent get them cut to fit
// their limit on a variable's length; Twilio gets the full text.
func Alert(title, body string) Message {
	return Message{Params: []Param{{Name: "title", Value: title}, {Name: "body", Value: body}}}
}

const maxVariable = 20

func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= maxVariable {
		return s
	}

	return string([]rune(s)[:maxVariable])
}

func (p *Package) deliver(ctx context.Context, route Route, message Message) error {
	cfg := p.ConfigFor(ctx)
	if message.Template == "" {
		message.Template = cfg.AlertTemplate
	}
	if cfg.Driver != Twilio {
		params := make([]Param, len(message.Params))
		for i, param := range message.Params {
			params[i] = Param{Name: param.Name, Value: clip(param.Value)}
		}
		message.Params = params
	}

	return p.Send(ctx, route.Phone, message)
}
