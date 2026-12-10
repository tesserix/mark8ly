package command

func help() any {
	return map[string]any{
		"name":       "mark8ly",
		"auth_stage": "browser-login",
		"commands": []string{
			"login ADMIN_URL [--no-browser]",
			"status",
			"stores",
			"use STORE_SLUG_OR_ID",
			"get STORE_RELATIVE_JSON_PATH",
			"logout",
			"help",
		},
		"automation": "Add --token-stdin to login to read an existing Mark8ly CLI grant from a pipe. Output is JSON.",
		"advanced_commands": []string{
			"auth discover --token-stdin [--api-url URL]",
			"auth login [--token-stdin] [--api-url URL] [--admin-url URL] [--store SLUG_OR_ID] [--login-origin ORIGIN]",
			"auth status",
			"auth logout",
			"stores list",
			"stores use --store SLUG_OR_ID [--admin-url URL]",
			"api get --path STORE_RELATIVE_JSON_PATH",
		},
		"notes": []string{
			"Platform admin URLs select the API origin and store slug automatically; the API must authorize that store.",
			"Use the Mark8ly store admin URL. Custom admin domains are not supported by the AWS CLI connection.",
			"Login opens browser sign-in and receives the token automatically after verification and approval. Token refresh is not implemented.",
			"Credentials use a private local file; logout removes that file without remote revocation.",
		},
	}
}
