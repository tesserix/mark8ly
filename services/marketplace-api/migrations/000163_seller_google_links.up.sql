SET lock_timeout = '5s';
SET statement_timeout = '30s';

CREATE TABLE seller_google_links (
    cognito_sub text PRIMARY KEY REFERENCES auth_identities(cognito_sub) ON DELETE CASCADE,
    google_subject text NOT NULL UNIQUE CHECK (google_subject <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    password_removed_at timestamptz
);
