/* The guest registration card, shared by the desk (New check-in, corrections,
   verifying a draft) and the guest kiosk page, so the two can never drift apart.
   It builds the fields as HTML (no inline styles — a strict CSP forbids them),
   reads them back, fills them from a saved stay, and runs a signature pad. */
(function () {
  "use strict";

  var ID_TYPES = ["Passport", "Aadhaar", "Driving licence", "Voter ID", "PAN", "Other"];

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  function fieldsHTML(p) {
    var opts = '<option value="">— choose —</option>';
    ID_TYPES.forEach(function (t) { opts += '<option value="' + esc(t) + '">' + esc(t) + "</option>"; });
    return (
      '<div class="row2">' +
      field(p, "name", "Full name", "text", "", true) +
      field(p, "nationality", "Nationality", "text", "", false) +
      "</div>" +
      field(p, "address", "Address (home or permanent)", "text", "", true) +
      '<fieldset class="field"><legend>Is this guest an Indian citizen?</legend><div class="radiogroup">' +
      radio(p, "citizen", "yes", "Yes") + radio(p, "citizen", "no", "No") + radio(p, "citizen", "unknown", "Not sure yet") +
      '</div><p class="hint">Leave it until you are sure — an unanswered question is flagged, never treated as "no Form III needed".</p></fieldset>' +
      '<fieldset class="field"><legend>Is this guest an OCI cardholder?</legend><div class="radiogroup">' +
      radio(p, "oci", "yes", "Yes") + radio(p, "oci", "no", "No") +
      '</div><p class="hint">An OCI cardholder\'s stay is reportable too, under the Rules, 2025.</p></fieldset>' +
      '<div class="row2">' +
      '<div class="field"><label for="' + p + '-idtype">Identity document</label><select id="' + p + '-idtype">' + opts + "</select></div>" +
      field(p, "idnumber", "Document number", "text", "", true) +
      "</div>" +
      field(p, "purpose", "Purpose of visit", "text", "Tourism, business, family…", true) +
      '<div class="row2">' +
      field(p, "vehicle", "Vehicle number (optional)", "text", "", false) +
      numField(p, "accompanying", "People accompanying", 0) +
      "</div>" +
      '<div class="row2">' +
      field(p, "room", "Room (optional)", "text", "", false) +
      dtField(p, "arrived", "Arrived — date & time", true) +
      "</div>" +
      '<p class="hint">The Form III 24-hour clock runs from the arrival time. Type the real time of arrival.</p>' +
      '<div class="row2">' +
      dateField(p, "from", "First night (optional)") +
      dateField(p, "to", "Expected departure (optional)") +
      "</div>" +
      field(p, "note", "Note (optional)", "text", "", false) +
      '<div class="field"><label for="' + p + '-sig">Signature</label>' +
      '<div class="sigwrap"><canvas id="' + p + '-sig" class="sigpad" width="420" height="160" aria-label="Signature pad"></canvas></div>' +
      '<div class="btnrow"><button class="btn ghost" type="button" id="' + p + '-sigclear">Clear signature</button></div>' +
      '<p class="hint">Sign with a finger or mouse. The signature is bound to this record by the tamper-evident hash.</p></div>'
    );
  }

  function field(p, id, label, type, ph, req) {
    return '<div class="field"><label for="' + p + "-" + id + '">' + esc(label) + "</label>" +
      '<div class="inp"><input type="' + type + '" id="' + p + "-" + id + '"' + (req ? " required" : "") +
      (ph ? ' placeholder="' + esc(ph) + '"' : "") + "></div></div>";
  }
  function numField(p, id, label, min) {
    return '<div class="field"><label for="' + p + "-" + id + '">' + esc(label) + "</label>" +
      '<div class="inp"><input type="number" id="' + p + "-" + id + '" min="' + min + '" step="1" value="0"></div></div>';
  }
  function dtField(p, id, label, req) {
    return '<div class="field"><label for="' + p + "-" + id + '">' + esc(label) + "</label>" +
      '<div class="inp"><input type="datetime-local" id="' + p + "-" + id + '"' + (req ? " required" : "") + "></div></div>";
  }
  function dateField(p, id, label) {
    return '<div class="field"><label for="' + p + "-" + id + '">' + esc(label) + "</label>" +
      '<div class="inp"><input type="date" id="' + p + "-" + id + '"></div></div>';
  }
  function radio(p, name, val, label) {
    return '<label><input type="radio" name="' + p + "-" + name + '" value="' + val + '"> ' + esc(label) + "</label>";
  }

  function val(id) { var e = document.getElementById(id); return e ? e.value.trim() : ""; }
  function radioVal(p, name) {
    var r = document.querySelector('input[name="' + p + "-" + name + '"]:checked');
    return r ? r.value : "";
  }

  // read collects the typed card. arrived is a datetime-local value with no
  // zone; the server reads it in the machine's local zone.
  function read(p) {
    return {
      Name: val(p + "-name"),
      Address: val(p + "-address"),
      Nationality: val(p + "-nationality"),
      IndianCitizen: radioVal(p, "citizen"),
      OCICardholder: radioVal(p, "oci"),
      IDType: val(p + "-idtype"),
      IDNumber: val(p + "-idnumber"),
      Purpose: val(p + "-purpose"),
      Vehicle: val(p + "-vehicle"),
      Accompanying: parseInt(val(p + "-accompanying") || "0", 10) || 0,
      Room: val(p + "-room"),
      ArrivedAt: val(p + "-arrived"),
      StayFrom: val(p + "-from"),
      StayTo: val(p + "-to"),
      Note: val(p + "-note"),
      SignatureSHA: ""
    };
  }

  function setVal(id, v) { var e = document.getElementById(id); if (e) e.value = v == null ? "" : v; }
  function setRadio(p, name, v) {
    var r = document.querySelector('input[name="' + p + "-" + name + '"][value="' + v + '"]');
    if (r) r.checked = true;
  }
  // set fills the form from a saved stay, through the same inputs read() uses.
  function set(p, s) {
    setVal(p + "-name", s.name); setVal(p + "-address", s.address); setVal(p + "-nationality", s.nationality);
    setRadio(p, "citizen", s.indianCitizen); setRadio(p, "oci", s.ociCardholder);
    setVal(p + "-idtype", s.idType); setVal(p + "-idnumber", s.idNumber); setVal(p + "-purpose", s.purpose);
    setVal(p + "-vehicle", s.vehicle); setVal(p + "-accompanying", s.accompanying || 0); setVal(p + "-room", s.room);
    setVal(p + "-arrived", toLocalInput(s.arrivedAt)); setVal(p + "-from", s.stayFrom); setVal(p + "-to", s.stayTo);
    setVal(p + "-note", s.note);
  }

  // toLocalInput turns an RFC3339 instant into the "YYYY-MM-DDTHH:MM" an
  // <input type=datetime-local> wants, in local time.
  function toLocalInput(inst) {
    if (!inst) return "";
    var d = new Date(inst);
    if (isNaN(d)) return "";
    var pad = function (n) { return (n < 10 ? "0" : "") + n; };
    return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()) + "T" + pad(d.getHours()) + ":" + pad(d.getMinutes());
  }

  // signature pad
  function pad(canvasId, clearId) {
    var c = document.getElementById(canvasId);
    if (!c) return { empty: function () { return true; }, dataURL: function () { return ""; }, clear: function () {} };
    var ctx = c.getContext("2d");
    var drawing = false, dirty = false, last = null;
    function pos(e) {
      var r = c.getBoundingClientRect();
      var x = (e.touches ? e.touches[0].clientX : e.clientX) - r.left;
      var y = (e.touches ? e.touches[0].clientY : e.clientY) - r.top;
      return { x: x * (c.width / r.width), y: y * (c.height / r.height) };
    }
    function start(e) { drawing = true; last = pos(e); e.preventDefault(); }
    function move(e) {
      if (!drawing) return;
      var pt = pos(e);
      ctx.strokeStyle = "#111"; ctx.lineWidth = 2; ctx.lineCap = "round";
      ctx.beginPath(); ctx.moveTo(last.x, last.y); ctx.lineTo(pt.x, pt.y); ctx.stroke();
      last = pt; dirty = true; e.preventDefault();
    }
    function end() { drawing = false; }
    c.addEventListener("pointerdown", start); c.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    var clr = document.getElementById(clearId);
    if (clr) clr.addEventListener("click", function () { ctx.clearRect(0, 0, c.width, c.height); dirty = false; });
    return {
      empty: function () { return !dirty; },
      clear: function () { ctx.clearRect(0, 0, c.width, c.height); dirty = false; },
      dataURL: function () { return dirty ? c.toDataURL("image/png") : ""; }
    };
  }

  window.GuestForm = { fieldsHTML: fieldsHTML, read: read, set: set, pad: pad };
})();
