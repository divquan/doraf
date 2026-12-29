package orders

import (
	"fmt"
	"testing"
)

func TestSummarizeDelivery(t *testing.T) {
	for _, test := range []struct {
		messages []string
		want     string
	}{
		{nil, "NOT_STARTED []"},
		{[]string{"SMS:DELIVERED"}, "DELIVERED [{SMS DELIVERED}]"},
		{[]string{"SMS:DELIVERED", "EMAIL:FAILED"}, "PARTIAL [{SMS DELIVERED} {EMAIL FAILED}]"},
		{[]string{"SMS:FAILED", "EMAIL:UNKNOWN", "SMS:DELIVERED"}, "UNKNOWN [{SMS PARTIAL} {EMAIL UNKNOWN}]"},
	} {
		status, channels := summarizeDelivery(test.messages)
		if got := fmt.Sprint(status, " ", channels); got != test.want {
			t.Errorf("%v: got %s, want %s", test.messages, got, test.want)
		}
	}
}
