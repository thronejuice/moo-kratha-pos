package push

import "testing"

func TestAllowedEndpointOnlyPushServices(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":              true,
		"https://updates.push.services.mozilla.com/wpush/v2/x": true,
		"https://web.push.apple.com/x":                         true,
		"https://db5p.notify.windows.com/w/?token=x":           true,
		"http://fcm.googleapis.com/x":                          false,
		"https://fcm.googleapis.com.evil.example/x":            false,
		"https://evilpush.apple.com/x":                         false,
		"https://fcm.googleapis.com:8081/x":                    false,
		"https://user@fcm.googleapis.com/x":                    false,
		"https://localhost/x":                                  false,
		"https://169.254.169.254/latest":                       false,
	} {
		if got := allowedEndpoint(raw); got != want {
			t.Errorf("allowedEndpoint(%q) = %v, want %v", raw, got, want)
		}
	}
}
