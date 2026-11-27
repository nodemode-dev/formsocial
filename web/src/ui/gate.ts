import { api, ApiError } from "../api/client";
import { ROUTES, type Principal } from "../api/types";
import { el, setText } from "./dom";

interface AuthState { needs_setup: boolean; user: Principal | null }

export async function signIn(root: HTMLElement): Promise<Principal> {
  const state = await api.get<AuthState>(ROUTES.auth + "/state");
  if (state.user) return state.user;

  const setup = state.needs_setup;
  const wrap = el("div", "gate");
  const form = el("form", "gate-card");
  const name = el("input", "", undefined, { name: "name", autocomplete: "username", required: true });
  const password = el("input", "", undefined, { name: "password", type: "password", autocomplete: setup ? "new-password" : "current-password", required: true, minlength: "10" });
  const nameField = el("label", "field", "User name");
  const passField = el("label", "field", "Password");
  nameField.append(name);
  passField.append(password);
  const error = el("div", "gate-error", "", { role: "alert" });
  const submit = el("button", "btn primary", setup ? "Create the owner" : "Sign in", { type: "submit" });
  form.append(
    el("h1", "", "FormSocial"),
    el("p", "", setup ? "Nobody has signed in to this server yet. The first account is its owner." : "Sign in to this server."),
    nameField,
    passField,
    error,
    submit,
  );
  wrap.append(form);
  root.append(wrap);
  name.focus();

  return new Promise<Principal>((resolve) => {
    form.addEventListener("submit", (ev) => {
      ev.preventDefault();
      submit.disabled = true;
      setText(error, "");
      api
        .post<{ user: Principal }>(ROUTES.auth + (setup ? "/setup" : "/login"), { name: name.value, password: password.value })
        .then((out) => {
          wrap.remove();
          resolve(out.user);
        })
        .catch((err: unknown) => {
          setText(error, err instanceof ApiError ? err.message : "The server did not answer.");
          submit.disabled = false;
        });
    });
  });
}
