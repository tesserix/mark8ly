// The provisioner is reachable only through an IAM-authorized Lambda function URL.
package main

import (
	"context"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	ctx := context.Background()
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal("provisioner initialization failed")
	}
	if os.Getenv("PROVIDER") == "shipstation" {
		target := carriersecrets.CredentialTarget(os.Getenv("STAGE"))
		if target.Account() == "" || cfg.Region != "ap-south-1" || os.Getenv("WRITER_ROLE") != target.Role("shipstation", "writer") {
			log.Fatal("invalid ShipStation provisioner environment")
		}
		api := sts.NewFromConfig(cfg)
		writer := func(provider string) shippingconnect.ScopedWriter {
			return shippingconnect.ScopedWriter{API: api, Role: target.Role(provider, "writer"), Region: cfg.Region, Account: target.Account(), Stage: string(target)}
		}
		serve(shippingconnect.StationWriter{Target: target, Stripe: writer("stripe-" + target.Mode()), API: writer("shipstation"), Easyship: writer("easyship")})
		return
	}
	api := ssm.NewFromConfig(cfg)
	// Read the DSN directly into memory; it is never written into the process environment.
	name := os.Getenv("DATABASE_PARAMETER")
	if name != "/mark8ly/development/marketplace-api/database-url" || os.Getenv("STAGE") != "development" {
		log.Fatal("provisioner configuration invalid")
	}
	parameter, err := api.GetParameter(ctx, &ssm.GetParameterInput{Name: &name, WithDecryption: boolptr(true)})
	if err != nil || parameter.Parameter == nil || parameter.Parameter.Value == nil || parameter.Parameter.Type != types.ParameterTypeSecureString {
		log.Fatal("provisioner database unavailable")
	}
	db, err := gorm.Open(postgres.Open(*parameter.Parameter.Value), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("provisioner database unavailable")
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal("provisioner database unavailable")
	}
	sqlDB.SetMaxOpenConns(2)
	sqlDB.SetMaxIdleConns(1)
	provisioner := shippingconnect.NewProvisioner(db, shippingconnect.ScopedWriter{API: sts.NewFromConfig(cfg), Role: os.Getenv("WRITER_ROLE"), Region: "ap-south-1", Account: "737498657979", Stage: "development"}, "development", os.Getenv("FULFILMENT_ENABLED") == "true", func(key, mode string) (shippingconnect.OriginVerifier, error) {
		return shipping.NewShippitCarrier(key, mode, nil)
	})
	serve(provisioner)
}
func serve(provisioner shippingconnect.Connector) {
	server := &http.Server{Addr: ":8091", Handler: shippingconnect.Handler(provisioner), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 30 * time.Second, ErrorLog: log.New(os.Stderr, "provisioner HTTP failure ", 0)}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("provisioner stopped")
	}
}
func boolptr(v bool) *bool { return &v }
