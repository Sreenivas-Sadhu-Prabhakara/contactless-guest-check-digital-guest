/* Desk application for the guest register. Talks only to /api on this same
   origin. Everything user-typed is put into the page with textContent, and no
   element is ever given an inline style attribute (a strict CSP drops those). */
(function () {
  "use strict";

  var STATE = null;      // last /api/state
  var correcting = 0;    // seq being corrected, 0 = a fresh check-in
  var reviewDraft = 0;   // draft id being reviewed in the verify tab
  var ciSig, vfSig;      // signature pads

  // ---------- small helpers ----------
  function $(id) { return document.getElementById(id); }
  function h(tag, opts, kids) {
    var e = document.createElement(tag);
    opts = opts || {};
    if (opts.class) e.className = opts.class;
    if (opts.text != null) e.textContent = opts.text;
    if (opts.attrs) for (var a in opts.attrs) e.setAttribute(a, opts.attrs[a]);
    if (opts.on) for (var ev in opts.on) e.addEventListener(ev, opts.on[ev]);
    (kids || []).forEach(function (k) { if (k) e.appendChild(typeof k === "string" ? document.createTextNode(k) : k); });
    return e;
  }
  function clear(e) { while (e && e.firstChild) e.removeChild(e.firstChild); }

  var flashTimer = null;
  function flash(msg, bad) {
    var f = $("flash");
    f.textContent = msg; f.hidden = false;
    f.className = "flash" + (bad ? " bad" : "");
    clearTimeout(flashTimer);
    flashTimer = setTimeout(function () { f.hidden = true; }, 5000);
  }

  function getJSON(url) {
    return fetch(url, { headers: { "Accept": "application/json" } }).then(function (r) {
      return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || ("HTTP " + r.status)); return j; });
    });
  }
  function postJSON(url, body) {
    return fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) })
      .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || ("HTTP " + r.status)); return j; }); });
  }
  // upload a PNG data URL as the signature; returns its sha
  function uploadSignature(dataURL) {
    if (!dataURL) return Promise.resolve("");
    return fetch(dataURL).then(function (r) { return r.blob(); }).then(function (blob) {
      return fetch("/api/signature", { method: "POST", headers: { "Content-Type": "image/png" }, body: blob })
        .then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error); return j.sha; }); });
    });
  }

  function fmtInstant(inst) {
    if (!inst) return "—";
    var d = new Date(inst);
    return isNaN(d) ? inst : d.toLocaleString();
  }
  function hoursLeft(mins) {
    var neg = mins < 0; var m = Math.abs(mins);
    var hh = Math.floor(m / 60), mm = m % 60;
    var s = hh + "h " + mm + "m";
    return neg ? s + " ago" : s + " left";
  }

  // ---------- tabs ----------
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    ["today", "register", "checkin", "verify", "formiii", "inspect", "settings"].forEach(function (t) {
      var p = $("panel-" + t); if (p) p.hidden = t !== name;
    });
  }

  // ---------- badges for a stay ----------
  function reportBadge(s) {
    var code = s.report.code;
    if (code === "reportable") return h("span", { class: "badge tool", text: "Reportable (Form III)" });
    if (code === "unknown") return h("span", { class: "badge warn", text: "Citizenship not stated" });
    return h("span", { class: "badge", text: "Not reportable" });
  }
  function filingBadge(label, f) {
    if (!f.required) return null;
    if (f.filed) return h("span", { class: "badge ok", text: label + " Form III filed: " + f.reference });
    if (f.deadline && f.deadline.overdue) return h("span", { class: "badge bad", text: label + " Form III OVERDUE — due " + fmtInstant(f.deadline.due) });
    if (f.deadline && f.deadline.known) return h("span", { class: "badge warn", text: label + " Form III due " + fmtInstant(f.deadline.due) + " (" + hoursLeft(f.deadline.minutesTo) + ")" });
    return h("span", { class: "badge warn", text: label + " Form III not filed" });
  }

  function guestCard(s, withActions) {
    var need = (s.arrival.required && !s.arrival.filed) || (s.departure.required && !s.departure.filed);
    var cls = "guestcard" + (need ? " need" : (s.report.code === "reportable" ? " reportable" : ""));
    var card = h("div", { class: cls });
    card.appendChild(h("h3", { text: "#" + s.id + "  " + s.stay.name }));
    card.appendChild(h("p", { class: "sub", text: (s.status === "departed" ? "Departed " + fmtInstant(s.departedAt) : "Staying") + (s.corrected ? " · corrected" : "") + " · verified by " + (s.stay.verifiedBy || "—") + (s.stay.source === "self" ? " (self check-in)" : "") }));

    var badges = h("div", { class: "badges" }, [reportBadge(s), filingBadge("Arrival", s.arrival), s.status === "departed" ? filingBadge("Departure", s.departure) : null]);
    card.appendChild(badges);

    var kv = h("dl", { class: "kv" });
    function row(k, v) { if (v !== "" && v != null) { kv.appendChild(h("dt", { text: k })); kv.appendChild(h("dd", { text: String(v) })); } }
    row("Address", s.stay.address);
    row("Nationality", s.stay.nationality);
    row("ID", s.stay.idType + " " + s.stay.idNumber);
    row("Purpose", s.stay.purpose);
    row("Arrived", fmtInstant(s.stay.arrivedAt));
    row("Room", s.stay.room);
    row("Vehicle", s.stay.vehicle);
    if (s.stay.accompanying) row("Accompanying", s.stay.accompanying);
    row("Note", s.stay.note);
    card.appendChild(kv);

    if (s.stay.signatureSha) {
      card.appendChild(h("img", { class: "sigshot", attrs: { src: "/api/signature?sha=" + encodeURIComponent(s.stay.signatureSha), alt: "Signature of " + s.stay.name } }));
    }

    if (withActions) {
      var btns = h("div", { class: "rowbtns" });
      if (s.status !== "departed") btns.appendChild(h("button", { class: "btn ghost", text: "Record departure", on: { click: function () { recordDeparture(card, s); } } }));
      if (s.report.code === "reportable") {
        var phase = s.status === "departed" && !s.departure.filed ? "departure" : "arrival";
        var fTarget = phase === "arrival" ? s.arrival : s.departure;
        if (!fTarget.filed) btns.appendChild(h("button", { class: "btn ghost", text: "Record Form III " + phase + " reference", on: { click: function () { recordFiling(card, s, phase); } } }));
      }
      btns.appendChild(h("button", { class: "btn ghost", text: "Correct this record", on: { click: function () { startCorrection(s); } } }));
      card.appendChild(btns);
    }
    return card;
  }

  // inline action: record departure
  function recordDeparture(card, s) {
    var old = card.querySelector(".inline-action"); if (old) old.remove();
    var inp = h("input", { attrs: { type: "datetime-local", id: "dep-" + s.id } });
    var box = h("div", { class: "inline-action field" }, [
      h("label", { text: "Departure date & time", attrs: { for: "dep-" + s.id } }),
      h("div", { class: "inp" }, [inp]),
      h("div", { class: "rowbtns" }, [
        h("button", { class: "btn primary", text: "Save departure", on: { click: function () {
          postJSON("/api/entry", { kind: "departure", departure: { Stay: s.id, DepartedAt: inp.value } })
            .then(function () { flash("Departure recorded."); load(); }).catch(function (e) { flash(e.message, true); });
        } } })
      ])
    ]);
    card.appendChild(box);
  }

  // inline action: record a Form III portal reference
  function recordFiling(card, s, phase) {
    var old = card.querySelector(".inline-action"); if (old) old.remove();
    var ref = h("input", { attrs: { type: "text", id: "ref-" + s.id, placeholder: "the reference the portal returned" } });
    var when = h("input", { attrs: { type: "datetime-local", id: "refw-" + s.id } });
    var box = h("div", { class: "inline-action" }, [
      h("p", { class: "muted", text: "File Form III (" + phase + ") on the government portal first, then record its reference here. This does not file anything." }),
      h("div", { class: "field" }, [h("label", { text: "Portal reference", attrs: { for: "ref-" + s.id } }), h("div", { class: "inp" }, [ref])]),
      h("div", { class: "field" }, [h("label", { text: "Filed at (optional)", attrs: { for: "refw-" + s.id } }), h("div", { class: "inp" }, [when])]),
      h("div", { class: "rowbtns" }, [
        h("button", { class: "btn primary", text: "Record as filed", on: { click: function () {
          postJSON("/api/entry", { kind: "formiii", formIII: { Stay: s.id, Phase: phase, Reference: ref.value, FiledAt: when.value } })
            .then(function () { flash("Form III " + phase + " reference recorded."); load(); }).catch(function (e) { flash(e.message, true); });
        } } })
      ])
    ]);
    card.appendChild(box);
  }

  // ---------- today ----------
  function renderToday() {
    var c = STATE.counts, g = $("today-stats");
    clear(g);
    [["Staying now", c.staying], ["On the register", c.guests], ["Reportable", c.reportable], ["Form III to do", c.actionNeeded, c.actionNeeded > 0]].forEach(function (s) {
      g.appendChild(h("div", { class: "stat" + (s[2] ? " flag" : "") }, [h("div", { class: "n", text: String(s[1]) }), h("div", { class: "l", text: s[0] })]));
    });
    var a = $("today-alerts"); clear(a);
    var probs = (STATE.state.problems || []);
    if (!probs.length) { a.appendChild(h("p", { class: "muted", text: "Nothing needs attention from what has been recorded." })); return; }
    probs.forEach(function (p) {
      var bad = /OVERDUE/.test(p.text);
      a.appendChild(h("div", { class: "alert" + (bad ? "" : " warn") }, [h("span", { text: p.text })]));
    });
  }

  // ---------- register ----------
  function renderRegister() {
    var list = $("register-list"); clear(list);
    var filter = $("reg-filter").value;
    var stays = (STATE.state.stays || []).filter(function (s) {
      if (filter === "staying") return s.status !== "departed";
      if (filter === "reportable") return s.report.code === "reportable";
      if (filter === "need") return (s.arrival.required && !s.arrival.filed) || (s.departure.required && !s.departure.filed);
      return true;
    });
    // worst first: action-needed, then reportable, then the rest; stable by id
    stays.sort(function (x, y) { return score(y) - score(x) || x.id - y.id; });
    $("register-empty").hidden = stays.length > 0;
    stays.forEach(function (s) { list.appendChild(guestCard(s, true)); });
  }
  function score(s) {
    if ((s.arrival.required && !s.arrival.filed) || (s.departure.required && !s.departure.filed)) return 3;
    if (s.report.code === "reportable") return 2;
    if (s.report.code === "unknown") return 1;
    return 0;
  }

  // ---------- new check-in / correction ----------
  function buildCheckinForm() {
    var host = $("checkin-fields");
    var reason = h("div", { class: "field", attrs: { id: "ci-reason-wrap" } }, [
      h("label", { text: "Reason for the correction", attrs: { for: "ci-reason" } }),
      h("div", { class: "inp" }, [h("input", { attrs: { type: "text", id: "ci-reason", placeholder: "what was wrong and why" } })])
    ]);
    reason.hidden = true;
    var banner = h("p", { class: "alert warn", attrs: { id: "ci-banner" } });
    banner.hidden = true;
    var verifier = h("div", { class: "field" }, [
      h("label", { text: "Verified at the desk by", attrs: { for: "ci-verifiedby" } }),
      h("div", { class: "inp" }, [h("input", { attrs: { type: "text", id: "ci-verifiedby", placeholder: "the desk operator's name" } })])
    ]);
    host.innerHTML = GuestForm.fieldsHTML("ci");
    host.insertBefore(banner, host.firstChild);
    host.appendChild(verifier);
    host.appendChild(reason);
    ciSig = GuestForm.pad("ci-sig", "ci-sigclear");
  }

  function startCorrection(s) {
    correcting = s.id; reviewDraft = 0;
    showTab("checkin");
    GuestForm.set("ci", s.stay);
    $("ci-verifiedby").value = s.stay.verifiedBy || "";
    var b = $("ci-banner"); b.hidden = false; b.textContent = "Correcting guest #" + s.id + " (" + s.stay.name + "). This writes a NEW line that supersedes the old one; the old line stays in the register.";
    $("ci-reason-wrap").hidden = false;
    $("ci-reason").value = "";
    window.scrollTo(0, 0);
  }

  function resetCheckin() {
    correcting = 0; reviewDraft = 0;
    $("ci-banner").hidden = true;
    $("ci-reason-wrap").hidden = true;
    if (ciSig) ciSig.clear();
  }
  function freshCheckin() { $("checkin-form").reset(); resetCheckin(); }

  function submitCheckin(e) {
    e.preventDefault();
    var stay = GuestForm.read("ci");
    stay.VerifiedBy = $("ci-verifiedby").value.trim();
    if (!stay.VerifiedBy) { flash("Say who at the desk is recording this.", true); return; }
    if (correcting && !$("ci-reason").value.trim()) { flash("Give a reason for the correction.", true); return; }
    var btn = e.submitter; if (btn) btn.disabled = true;
    var draftAtSubmit = reviewDraft, correctingAtSubmit = correcting;
    uploadSignature(ciSig ? ciSig.dataURL() : "").then(function (sha) {
      stay.SignatureSHA = sha;
      if (draftAtSubmit) return postJSON("/api/draft/commit", { draft: draftAtSubmit, verifiedBy: stay.VerifiedBy, stay: stay });
      var body = { kind: "stay", stay: stay };
      if (correctingAtSubmit) { body.supersedes = correctingAtSubmit; body.reason = $("ci-reason").value.trim(); }
      return postJSON("/api/entry", body);
    }).then(function (res) {
      (res.warnings || []).forEach(function (w) { flash(w.text, true); });
      flash(draftAtSubmit ? "Check-in verified and recorded." : (correctingAtSubmit ? "Correction recorded." : "Guest recorded."));
      freshCheckin(); load();
    }).catch(function (err) { flash(err.message, true); }).finally(function () { if (btn) btn.disabled = false; });
  }

  // ---------- verify (drafts) ----------
  function renderVerify() {
    var list = $("verify-list"); clear(list);
    var drafts = STATE.drafts || [];
    $("verify-empty").hidden = drafts.length > 0;
    drafts.forEach(function (d) {
      var card = h("div", { class: "guestcard" });
      card.appendChild(h("h3", { text: "Draft #" + d.id + "  " + (d.stay.name || "(no name)") }));
      card.appendChild(h("p", { class: "sub", text: "Submitted " + fmtInstant(d.submittedAt) + " · NOT yet in the register" }));
      var kv = h("dl", { class: "kv" });
      [["Address", d.stay.address], ["Nationality", d.stay.nationality], ["ID", (d.stay.idType || "") + " " + (d.stay.idNumber || "")], ["Arrived", fmtInstant(d.stay.arrivedAt)]].forEach(function (r) {
        kv.appendChild(h("dt", { text: r[0] })); kv.appendChild(h("dd", { text: r[1] }));
      });
      card.appendChild(kv);
      card.appendChild(h("div", { class: "rowbtns" }, [
        h("button", { class: "btn primary", text: "Review & commit", on: { click: function () { openReview(d); } } }),
        h("button", { class: "btn ghost", text: "Discard", on: { click: function () { discardDraft(d.id); } } })
      ]));
      list.appendChild(card);
    });
    // QR for the self check-in link
    var url = location.origin + "/kiosk.html";
    $("verify-url").textContent = url;
    $("verify-qr").src = "/api/qr?url=" + encodeURIComponent(url);
  }

  function openReview(d) {
    reviewDraft = d.id;
    // Reuse the check-in form in correction-less mode, pre-filled with the draft.
    showTab("checkin");
    GuestForm.set("ci", d.stay);
    correcting = 0;
    var b = $("ci-banner"); b.hidden = false;
    b.textContent = "Verifying self check-in draft #" + d.id + ". Check it against the guest's ID, fix anything, then record it.";
    $("ci-reason-wrap").hidden = true;
    window.scrollTo(0, 0);
    // One-shot submit handler path: mark that committing should also drop the draft.
  }

  function discardDraft(id) {
    postJSON("/api/draft/discard", { draft: id }).then(function () { flash("Draft discarded."); load(); }).catch(function (e) { flash(e.message, true); });
  }

  // ---------- form III ----------
  function renderFormIII() {
    $("formiii-law").textContent = STATE.rules.rules2025 + "  " + STATE.rules.oci + "  " + STATE.rules.penaltyNote;
    var list = $("formiii-list"); clear(list);
    var stays = (STATE.state.stays || []).filter(function (s) { return s.report.code === "reportable"; });
    $("formiii-empty").hidden = stays.length > 0;
    stays.forEach(function (s) {
      var card = guestCard(s, true);
      card.appendChild(h("h4", { text: "Details to transcribe onto Form III" }));
      card.appendChild(h("p", { class: "muted", text: "This is the tool's own working layout, not a copy of the prescribed form. Check field names against the current Form III on the portal." }));
      card.appendChild(h("pre", { class: "datasheet", attrs: { tabindex: "0" }, text: dataSheet(s) }));
      list.appendChild(card);
    });
  }
  function dataSheet(s) {
    return [
      "Name                : " + s.stay.name,
      "Nationality         : " + s.stay.nationality,
      "Indian citizen      : " + s.stay.indianCitizen,
      "OCI cardholder      : " + s.stay.ociCardholder,
      "Passport/ID type    : " + s.stay.idType,
      "Passport/ID number  : " + s.stay.idNumber,
      "Address             : " + s.stay.address,
      "Purpose of visit    : " + s.stay.purpose,
      "Arrived at          : " + fmtInstant(s.stay.arrivedAt),
      "Expected departure  : " + (s.stay.stayTo || "—"),
      "Departed at         : " + (s.status === "departed" ? fmtInstant(s.departedAt) : "— still staying —"),
      "Arrival report due  : " + (s.arrival.deadline.known ? fmtInstant(s.arrival.deadline.due) : "—") + (s.arrival.filed ? "  [FILED: " + s.arrival.reference + "]" : "  [NOT FILED]")
    ].join("\n");
  }

  // ---------- inspection ----------
  function runSearch(url, where) {
    getJSON(url).then(function (res) {
      $("search-label").textContent = res.stays.length + " result(s): " + res.label;
      var list = $("search-list"); clear(list);
      if (!res.stays.length) { list.appendChild(h("p", { class: "empty", text: "No guest matched " + res.label + "." })); return; }
      res.stays.forEach(function (s) { list.appendChild(guestCard(s, false)); });
      // keep the CSV link in step with a range search
      $("export-link").href = url.replace("/api/search", "/api/register.csv");
    }).catch(function (e) { flash(e.message, true); });
  }

  // ---------- settings ----------
  function renderSettings() {
    var s = STATE.state.settings;
    $("set-hotel").value = s.hotel || ""; $("set-place").value = s.place || ""; $("set-address").value = s.address || "";
    $("set-licence").value = s.licenceNo || "";
    $("set-arrival").value = s.arrivalWindowHours; $("set-departure").value = s.departureWindowHours; $("set-retention").value = s.retentionDays;
    $("set-format").value = s.formatNote || "";
    $("windows-src").textContent = STATE.rules.retention + "  " + STATE.rules.sarais;
    $("data-file").textContent = STATE.dataFile;
    $("data-file-full").textContent = STATE.dataFile;
    renderEntries();
  }
  function renderEntries() {
    var box = $("entries-list");
    getJSON("/api/entries").then(function (entries) {
      clear(box);
      if (!entries.length) { box.appendChild(h("p", { class: "muted", text: "No entries yet." })); return; }
      entries.forEach(function (e) {
        var line = "#" + e.seq + "  " + e.kind + (e.supersedes ? " (corrects #" + e.supersedes + ")" : "") + (e.void ? " VOID" : "") +
          "  " + fmtInstant(e.recordedAt) + (e.reason ? "  — " + e.reason : "");
        box.appendChild(h("div", { text: line }));
      });
    });
  }
  function submitSettings(e) {
    e.preventDefault();
    postJSON("/api/entry", { kind: "settings", settings: {
      Hotel: $("set-hotel").value, Place: $("set-place").value, Address: $("set-address").value, LicenceNo: $("set-licence").value,
      FormatNote: $("set-format").value,
      ArrivalWindow: parseInt($("set-arrival").value, 10) || 0, DepartWindow: parseInt($("set-departure").value, 10) || 0,
      RetentionDays: parseInt($("set-retention").value, 10) || 0
    } }).then(function () { flash("Settings saved."); load(); }).catch(function (err) { flash(err.message, true); });
  }
  function runVerify() {
    getJSON("/api/verify").then(function (res) {
      var box = $("verify-result"); clear(box);
      if (!res.break) {
        box.appendChild(h("p", {}, [h("span", { class: "badge ok", text: "Intact" }), " all " + res.entries + " entries chain correctly."]));
      } else {
        box.appendChild(h("div", { class: "alert" }, [h("span", { text: "Chain breaks at entry #" + (res.break.seq || res.break.index) + ": " + res.break.why })]));
      }
    }).catch(function (e) { flash(e.message, true); });
  }

  // ---------- load & wire ----------
  function renderChainAlert() {
    var box = $("chain-alert"); clear(box);
    if (STATE.chain) {
      box.appendChild(h("div", { class: "alert" }, [h("strong", { class: "who", text: "The register file has changed since it was written. " }), h("span", { text: "Entry #" + (STATE.chain.seq || STATE.chain.index) + ": " + STATE.chain.why + ". No more can be recorded until a good backup is put in its place." })]));
    }
  }

  function render() {
    renderChainAlert();
    renderToday();
    renderRegister();
    renderVerify();
    renderFormIII();
    renderSettings();
  }

  function load() { return getJSON("/api/state").then(function (s) { STATE = s; render(); }).catch(function (e) { flash(e.message, true); }); }

  function init() {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.addEventListener("click", function () {
        var name = b.getAttribute("data-tab");
        showTab(name);
        // Clicking the tab itself always starts a blank check-in, so a review
        // or correction left half-done cannot be committed against a fresh guest.
        if (name === "checkin") freshCheckin();
      });
    });
    buildCheckinForm();
    $("checkin-form").addEventListener("submit", submitCheckin);
    $("checkin-form").addEventListener("reset", function () { setTimeout(resetCheckin, 0); });
    $("reg-filter").addEventListener("change", renderRegister);
    $("settings-form").addEventListener("submit", submitSettings);
    $("verify-btn").addEventListener("click", runVerify);
    $("s-run").addEventListener("click", function () {
      var name = $("s-name").value.trim(), date = $("s-date").value;
      if (name) runSearch("/api/search?q=" + encodeURIComponent(name));
      else if (date) runSearch("/api/search?date=" + encodeURIComponent(date));
      else flash("Type a name or pick a day.", true);
    });
    $("s-range").addEventListener("click", function () {
      runSearch("/api/search?from=" + encodeURIComponent($("s-from").value) + "&to=" + encodeURIComponent($("s-to").value));
    });
    $("print-btn").addEventListener("click", function () { window.print(); });
    load();
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
