package storefront

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/customer"
)

func TestSignedInAs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if signedInAs(c, "asha@example.com") {
		t.Fatal("guest treated as signed in")
	}
	c.Set(CustomerProfileKey, &customer.CustomerProfile{Email: "Asha@Example.com"})
	if !signedInAs(c, " asha@example.com") {
		t.Error("owner's own email refused")
	}
	if signedInAs(c, "victim@example.com") {
		t.Error("signed-in buyer could spend another account's points")
	}
}
