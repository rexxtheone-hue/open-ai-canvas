package app

import (
	"errors"
	"fmt"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestPaymentConfigStillMatchesAfterPluginUpgrade(t *testing.T) {
	config := &model.PaymentProviderConfig{ProviderID: "stripe-checkout", PluginID: "official-payment-stripe", PluginVersion: "1.0.0", Version: 1}
	order := &model.PaymentOrder{ProviderID: "stripe-checkout", PluginID: "official-payment-stripe", PluginVersion: "1.1.0", ProviderConfigVersion: 1}
	if !paymentConfigMatchesOrder(config, order) {
		t.Fatal("an order made after a plugin upgrade must still be queried with the same config")
	}
	for _, changed := range []func(*model.PaymentOrder){
		func(o *model.PaymentOrder) { o.ProviderConfigVersion = 2 },
		func(o *model.PaymentOrder) { o.ProviderID = "other" },
		func(o *model.PaymentOrder) { o.PluginID = "other" },
	} {
		copy := *order
		changed(&copy)
		if paymentConfigMatchesOrder(config, &copy) {
			t.Fatalf("a different config must not match %+v", copy)
		}
	}
	if got := safePaymentError(fmt.Errorf("query: %w", repository.ErrPaymentOrderStateConflict)); got != repository.ErrPaymentOrderStateConflict.Error() {
		t.Fatalf("got %q", got)
	}
	if got := safePaymentError(errors.New("secret sk_live_x")); got != "*errors.errorString" {
		t.Fatalf("unknown errors must not be logged as text, got %q", got)
	}
}

func TestPaymentCustomerEmailOnlyPassesRealAddresses(t *testing.T) {
	for email, want := range map[string]string{"buyer@example.com": "buyer@example.com", " a@b.co ": "a@b.co", "": "", "not-an-email": "", "Name <x@y.com>": ""} {
		if got := paymentCustomerEmail(&model.User{Email: email}); got != want {
			t.Fatalf("%q: got %q, want %q", email, got, want)
		}
	}
}
