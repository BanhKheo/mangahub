import { $, formData, toast } from "../ui.js";

export function bindAuth({ auth, onLogin }) {
  $("#show-login").onclick = () => toggleAuth(true);
  $("#show-register").onclick = () => toggleAuth(false);
  function toggleAuth(login) {
    $("#login-form").hidden = !login;
    $("#register-form").hidden = login;
    $("#show-login").classList.toggle("active", login);
    $("#show-register").classList.toggle("active", !login);
  }

  $("#login-form").onsubmit = async (e) => {
    e.preventDefault();
    try {
      const result = await auth.login(formData(e.target));
      onLogin(result);
      toast("Welcome back, " + result.user.username + "!");
    } catch (err) { toast(err.message, "error"); }
  };

  $("#register-form").onsubmit = async (e) => {
    e.preventDefault();
    try {
      const result = await auth.register(formData(e.target));
      onLogin(result);
      toast("Account created. Welcome, " + result.user.username + "!");
    } catch (err) { toast(err.message, "error"); }
  };
}
