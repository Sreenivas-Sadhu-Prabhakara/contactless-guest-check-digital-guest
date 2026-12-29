/* The guest kiosk page. Builds the same registration card as the desk, captures
   a signature, and sends it to /api/draft — a draft the desk must verify. It
   never writes to the register directly. Same-origin only. */
(function () {
  "use strict";
  function $(id) { return document.getElementById(id); }

  var sig;
  var flashTimer = null;
  function flash(msg, bad) {
    var f = $("flash"); f.textContent = msg; f.hidden = false; f.className = "flash" + (bad ? " bad" : "");
    clearTimeout(flashTimer); flashTimer = setTimeout(function () { f.hidden = true; }, 6000);
  }

  function uploadSignature(dataURL) {
    if (!dataURL) return Promise.resolve("");
    return fetch(dataURL).then(function (r) { return r.blob(); }).then(function (blob) {
      return fetch("/api/signature", { method: "POST", headers: { "Content-Type": "image/png" }, body: blob })
        .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error); return j.sha; }); });
    });
  }

  function submit(e) {
    e.preventDefault();
    var stay = GuestForm.read("k");
    var btn = e.submitter; if (btn) btn.disabled = true;
    uploadSignature(sig ? sig.dataURL() : "").then(function (sha) {
      stay.SignatureSHA = sha;
      return fetch("/api/draft", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ stay: stay }) })
        .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || ("HTTP " + r.status)); return j; }); });
    }).then(function () {
      $("form-card").hidden = true; $("done-card").hidden = false; window.scrollTo(0, 0);
    }).catch(function (err) { flash(err.message, true); }).finally(function () { if (btn) btn.disabled = false; });
  }

  function init() {
    $("kiosk-fields").innerHTML = GuestForm.fieldsHTML("k");
    sig = GuestForm.pad("k-sig", "k-sigclear");
    $("kiosk-form").addEventListener("submit", submit);
    $("again").addEventListener("click", function () {
      $("kiosk-form").reset(); if (sig) sig.clear(); $("done-card").hidden = true; $("form-card").hidden = false;
    });
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
