// Command link-user gives an existing mark8ly user (a Zitadel-era id) a
// Cognito sign-in in the sellers pool, for the move to IDENTITY_PROVIDER=cognito:
//
//	link-user --email <login email> --user-id <existing mark8ly user id>
//
// It creates the account (verified email, no Cognito invitation) with a random
// permanent password nobody ever sees, maps it to the user id in
// auth_identities, rewrites tenant_members/store_members rows keyed by the
// user's email (authz-import keeps email-keyed OpenFGA subjects as-is) to the
// user id, and has Cognito email the user a password reset code.
//
// Reads DATABASE_URL (the marketplace database), COGNITO_SELLER_POOL_ID and
// COGNITO_SELLER_CLIENT_ID. Safe to rerun; a rerun sends another reset code.
// An email already linked to a different user fails the run.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/lib/pq"

	"github.com/mark8ly/marketplace-api/internal/platform/identity"
)

func main() {
	email := flag.String("email", "", "the login email for the new sign-in")
	userID := flag.String("user-id", "", "the existing mark8ly user id")
	flag.Parse()
	dsn, pool, client := os.Getenv("DATABASE_URL"), os.Getenv("COGNITO_SELLER_POOL_ID"), os.Getenv("COGNITO_SELLER_CLIENT_ID")
	if *email == "" || *userID == "" || dsn == "" || pool == "" || client == "" {
		fail(errors.New("--email, --user-id, DATABASE_URL, COGNITO_SELLER_POOL_ID and COGNITO_SELLER_CLIENT_ID are required"))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fail(err)
	}
	defer db.Close()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		fail(err)
	}
	cognito := identity.NewCognito(cip.NewFromConfig(awsCfg), db, pool, client)
	if err := run(ctx, os.Stdout, cognito, sqlMembers{db}, *email, *userID); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "link-user:", err)
	os.Exit(1)
}

// linker is the part of *identity.Cognito link-user uses.
type linker interface {
	LinkExisting(ctx context.Context, email, userID, password string) error
	SendPasswordResetCode(ctx context.Context, email string) error
}

// members is the role tables plus what the platform schema knows of a user's emails.
type members interface {
	// knownEmails returns the emails the platform schema has on record for userID.
	knownEmails(ctx context.Context, userID string) ([]string, error)
	// rekey moves rows keyed by any of emails (case-insensitive) to userID.
	rekey(ctx context.Context, emails []string, userID string) (int64, error)
}

func run(ctx context.Context, out io.Writer, l linker, m members, email, userID string) error {
	email, userID = strings.TrimSpace(email), strings.TrimSpace(userID)
	if userID == "" || !strings.Contains(email, "@") || strings.Contains(userID, "@") {
		// An email as the user id would have the rekey delete the rows it just wrote.
		return errors.New("--email must be an email and --user-id a mark8ly user id, not an email")
	}
	if err := l.LinkExisting(ctx, email, userID, randomPassword()); err != nil {
		return fmt.Errorf("link: %w", err)
	}
	fmt.Fprintln(out, "link-user: sign-in account linked")

	known, err := m.knownEmails(ctx, userID)
	if err != nil {
		return fmt.Errorf("look up old email: %w", err)
	}
	if len(known) == 0 {
		fmt.Fprintln(out, "link-user: note: no old email on record for this user; rekeying rows keyed by the login email only") //nolint:logging-smoke // fixed text, no personal data
	}
	n, err := m.rekey(ctx, append(known, email), userID)
	if err != nil {
		return fmt.Errorf("rekey roles: %w", err)
	}
	fmt.Fprintf(out, "link-user: moved %d email-keyed role rows to the user id\n", n) //nolint:logging-smoke // a count only

	if err := l.SendPasswordResetCode(ctx, email); err != nil {
		return fmt.Errorf("send reset code: %w", err)
	}
	fmt.Fprintln(out, "link-user: password reset code sent") //nolint:logging-smoke // fixed text, no personal data
	return nil
}

// randomPassword (56 characters, 260 random bits) meets any Cognito policy:
// length, upper, lower, number, symbol. It is set and dropped; nobody signs in with it.
func randomPassword() string {
	return rand.Text() + rand.Text() + "aA1!"
}

type sqlMembers struct{ db *sql.DB }

// The DATABASE_URL connection has no search_path=platform, so platform tables are qualified.
func (s sqlMembers) knownEmails(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT lower(owner_email) FROM platform.tenants WHERE owner_user_id = $1
		UNION
		SELECT lower(email) FROM platform.invitations WHERE accepted_by_user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var emails []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		emails = append(emails, e)
	}
	return emails, rows.Err()
}

func (s sqlMembers) rekey(ctx context.Context, emails []string, userID string) (int64, error) {
	for i, e := range emails {
		emails[i] = strings.ToLower(strings.TrimSpace(e))
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var moved int64
	for _, t := range []struct{ table, object string }{{"tenant_members", "tenant_id"}, {"store_members", "store_id"}} {
		// Copy then delete: the user may already hold the same role under the id.
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+t.table+` (`+t.object+`, user_id, role)
			SELECT `+t.object+`, $2, role FROM `+t.table+` WHERE lower(user_id) = ANY($1)
			ON CONFLICT DO NOTHING`, pq.Array(emails), userID); err != nil {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM `+t.table+` WHERE lower(user_id) = ANY($1)`, pq.Array(emails))
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		moved += n
	}
	return moved, tx.Commit()
}
