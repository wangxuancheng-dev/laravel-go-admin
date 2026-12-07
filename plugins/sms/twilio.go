package sms

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
)

const (
	defaultTwilioCode  = "Your verification code is {code}"
	defaultTwilioAlert = "{title}: {body}"
)

type twilioAnswer struct {
	SID     string `json:"sid"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c Config) sendTwilio(ctx context.Context, phone string, message Message) error {
	form := url.Values{
		"To":   {phone},
		"From": {c.TwilioFrom},
		"Body": {c.twilioBody(message)},
	}

	res, err := httpclient.
		BasicAuth(c.TwilioAccountSID, c.TwilioAuthToken).
		Form(form).
		Post(ctx, c.TwilioEndpoint+"/2010-04-01/Accounts/"+url.PathEscape(c.TwilioAccountSID)+"/Messages.json")
	if err != nil {
		return &Error{Provider: Twilio, Description: err.Error()}
	}
	got, err := res.JSON[twilioAnswer]()
	if err != nil {
		return &Error{Provider: Twilio, Description: err.Error(), permanent: !res.ServerError() && res.Failed()}
	}
	if !res.Successful() || got.SID == "" {
		description := got.Message
		if description == "" {
			description = "the gateway answered " + strconv.Itoa(res.Status)
		}
		var code string
		if got.Code != 0 {
			code = strconv.Itoa(got.Code)
		}

		return &Error{Provider: Twilio, Code: code, Description: description, permanent: httpclient.PermanentStatus(res.Status)}
	}

	return nil
}

// twilioBody builds the free text of the message: the template with {name}
// (and {1}, {2}, ... by position) replaced by the message's params, led by the
// signature when one is set.
func (c Config) twilioBody(message Message) string {
	pairs := make([]string, 0, len(message.Params)*4)
	for i, p := range message.Params {
		pairs = append(pairs, "{"+p.Name+"}", p.Value, "{"+strconv.Itoa(i+1)+"}", p.Value)
	}
	body := strings.NewReplacer(pairs...).Replace(message.Template)
	if c.SignName != "" {
		body = "[" + c.SignName + "] " + body
	}

	return body
}
