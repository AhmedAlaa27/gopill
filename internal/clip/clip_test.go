package clip

import "testing"

func TestPickTargetImage(t *testing.T) {
	if got, secret := pickTarget([]string{"TARGETS", "UTF8_STRING", "image/png"}); got != "image/png" || secret {
		t.Fatalf("got %q %v", got, secret)
	}
}

func TestPickTargetText(t *testing.T) {
	if got, secret := pickTarget([]string{"STRING", "UTF8_STRING"}); got != "UTF8_STRING" || secret {
		t.Fatalf("got %q %v", got, secret)
	}
	if got, _ := pickTarget([]string{"STRING", "text/plain;charset=utf-8"}); got != "text/plain;charset=utf-8" {
		t.Fatalf("got %q", got)
	}
}

func TestPickTargetSecret(t *testing.T) {
	if got, secret := pickTarget([]string{"TARGETS", "UTF8_STRING", "x-kde-passwordManagerHint"}); got != "" || !secret {
		t.Fatalf("got %q %v", got, secret)
	}
}

func TestPickTargetNone(t *testing.T) {
	if got, secret := pickTarget([]string{"TARGETS", "MULTIPLE"}); got != "" || secret {
		t.Fatalf("got %q %v", got, secret)
	}
}
