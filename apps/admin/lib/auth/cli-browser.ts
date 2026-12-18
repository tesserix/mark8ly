import { isValidSlugReturnUrl } from "./host-policy";

export interface CLIBrowserRequest {
  callback: string;
  state: string;
  key: string;
  admin: string;
}

export function parseCLIBrowserRequest(
  input: Partial<Record<keyof CLIBrowserRequest, unknown>>,
): CLIBrowserRequest {
  const { callback, state, key, admin } = input;
  if (
    typeof callback !== "string" ||
    typeof state !== "string" ||
    typeof key !== "string" ||
    typeof admin !== "string" ||
    !/^[A-Za-z0-9_-]{43}$/.test(state) ||
    !/^[A-Za-z0-9_-]{256,1024}$/.test(key)
  ) {
    throw new Error(
      "Invalid CLI connection request. Start login again from your terminal.",
    );
  }
  // Older clients supplied a full loopback URL. Normalize it before
  // sending the request through OAuth redirects or server actions.
  const port = /^(?:http:\/\/127\.0\.0\.1:([1-9]\d{3,4})\/callback|([1-9]\d{3,4}))$/.exec(callback);
  const listener = port?.[1] ?? port?.[2];
  if (!listener || Number(listener) < 1024 || Number(listener) > 65535) {
    throw new Error(
      "The CLI callback must use its temporary loopback listener.",
    );
  }
  const site = new URL(admin);
  if (
    !isValidSlugReturnUrl(admin) ||
    site.port ||
    site.username ||
    site.password ||
    site.pathname !== "/" ||
    site.search ||
    site.hash
  ) {
    throw new Error("Invalid store admin site.");
  }
  return { callback: listener, state, key, admin: site.origin };
}

export function submitCLIResponse(
  request: CLIBrowserRequest,
  fields: Record<string, string>,
) {
  const form = document.createElement("form");
  form.method = "POST";
  const { callback } = parseCLIBrowserRequest(request);
  form.action = `http://127.0.0.1:${callback}/callback`;
  for (const [name, value] of Object.entries({
    state: request.state,
    ...fields,
  })) {
    const input = document.createElement("input");
    input.type = "hidden";
    input.name = name;
    input.value = value;
    form.appendChild(input);
  }
  document.body.appendChild(form);
  form.submit();
}
