/* Craft fair tracker: the local interface.
 * Every rule lives in the Go package behind /api. This file shows the answers
 * and sends back what was typed. All typed text goes in with textContent, never
 * as markup. */
(function () {
  "use strict";

  var state = null;      // the last /api/state answer
  var editing = null;    // the fair a form was opened on, as it was then
  var calShift = 0;      // months the calendar is moved from this month

  /* ---------- helpers ---------- */

  function byId(id) { return document.getElementById(id); }
  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = text;
    return node;
  }
  function put(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }
  function button(text, onClick) {
    var b = el("button", "small", text);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }
  function plural(n, one, many) { return n + " " + (n === 1 ? one : many); }

  var MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  function day(date) {
    if (!date) return "not recorded";
    var p = date.split("-");
    return Number(p[2]) + " " + MONTHS[p[1] - 1] + " " + p[0];
  }
  function range(from, to) { return from === to ? day(from) : day(from) + " to " + day(to); }

  // Amounts stay text from the server to the screen; only the commas are added here.
  function money(amount) {
    if (amount === null || amount === undefined) return "not recorded";
    var minus = amount.charAt(0) === "-" ? "−" : "";
    var p = amount.replace("-", "").split(".");
    var whole = state.currency === "INR"
      ? p[0].replace(/(\d)(?=(\d\d)*\d{3}$)/g, "$1,")
      : p[0].replace(/(\d)(?=(\d{3})+$)/g, "$1,");
    return minus + (state.currency === "PHP" ? "₱" : "₹") + whole + "." + p[1];
  }

  function flash(message, bad) {
    var box = byId("flash");
    box.textContent = message || "";
    box.className = "flash" + (bad ? " bad" : "");
    box.hidden = !message;
  }

  function api(method, path, body) {
    return fetch(path, {
      method: method,
      headers: body ? { "Content-Type": "application/json" } : {},
      body: body ? JSON.stringify(body) : undefined
    }).catch(function () {
      throw new Error("NOT SAVED OR LOADED: the tool is not answering. Is its window still open? Anything typed in an open form is still there.");
    }).then(function (res) {
      return res.json().then(function (data) {
        if (res.ok) return data;
        var err = new Error(data.error);
        err.status = res.status;
        throw err;
      });
    });
  }

  function load() {
    return api("GET", "api/state").then(function (data) { state = data; draw(); });
  }
  function trouble(err) {
    flash(err.message, true);
    byId("flash").scrollIntoView({ block: "center" });
  }

  // save sends one whole fair. The server refuses it if the fair changed since it was read.
  function save(fair, done) {
    return api("PUT", "api/fair", fair).then(function (saved) {
      return load().then(function () { flash(done); return saved; });
    });
  }
  // change is for the controls on a card: one field, saved at once, put back if refused.
  function change(fair, fields) {
    save(Object.assign({}, fair, fields), "Saved: " + fair.name + ".").catch(function (err) {
      load().catch(draw).then(function () { trouble(err); }); // draw puts the control back even when the tool has stopped
    });
  }

  /* ---------- tabs ---------- */

  function show(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", String(on));
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { show(b.getAttribute("data-tab")); });
  });
  document.querySelectorAll("[data-print]").forEach(function (b) {
    b.addEventListener("click", function () { window.print(); });
  });

  function openCard(id) {
    show("fairs");
    var card = byId("fair-" + id);
    card.scrollIntoView();
    card.focus({ preventScroll: true });
  }

  /* ---------- drawing ---------- */

  function draw() {
    byId("today-line").textContent = "Today is " + day(state.today) + " by this computer's clock.";
    byId("currency").value = state.currency;
    byId("currency").disabled = state.currencyLocked;
    byId("currency-hint").textContent = state.currencyLocked ? "fixed once an amount is recorded" : "one for all fairs";
    byId("data-file").textContent = state.dataFile;
    byId("soon").textContent = state.soonDays;
    drawNext();
    drawCards();
    drawCalendar();
    drawRanking();
    var names = byId("names"), seen = {};
    names.replaceChildren();
    state.fairs.forEach(function (f) {
      if (seen[f.name]) return;
      seen[f.name] = true;
      var o = el("option");
      o.value = f.name;
      names.appendChild(o);
    });
  }

  var LEVELS = { overdue: "Late", soon: "Soon", unknown: "Not known", later: "Later" };

  function when(a) {
    if (!a.due) return "";
    var days = a.days === 0 ? "today" : a.days < 0 ? plural(-a.days, "day", "days") + " ago" : "in " + plural(a.days, "day", "days");
    return day(a.due) + " (" + days + ")" + (a.guess ? ", date not confirmed" : "");
  }

  function drawNext() {
    var n = { overdue: 0, soon: 0, unknown: 0, later: 0 }, waiting = 0;
    state.actions.forEach(function (a) { n[a.level]++; });
    state.fairs.forEach(function (f) { if (f.status === "applied" || f.status === "waitlisted") waiting++; });
    var line;
    if (!state.fairs.length) {
      line = "No fairs are recorded yet, so nothing is being watched. Start with Fairs, then Add a fair.";
    } else {
      line = n.overdue + " late, " + n.soon + " within " + state.soonDays + " days, " + n.unknown + " not known" +
        (waiting ? ", " + waiting + " waiting for an answer" : "") + ". This covers " + plural(state.fairs.length, "fair", "fairs") + " you recorded.";
    }
    byId("headline").textContent = line;

    var host = byId("actions");
    host.replaceChildren();
    state.actions.forEach(function (a) {
      var top = put(el("p", "top"), el("span", "chip " + a.level, LEVELS[a.level]), el("strong", "", a.fair),
        el("span", "", when(a)), button("Open", function () { openCard(a.fairId); }));
      host.appendChild(put(el("div", "item " + a.level), top, el("p", "", a.what)));
    });

    host = byId("clashes");
    host.replaceChildren();
    var CLASH = { booked: "Double-booked", possible: "Possible clash", note: "Dates overlap" };
    state.clashes.forEach(function (c) {
      var top = put(el("p", "top"), el("span", "chip " + c.severity, CLASH[c.severity]), el("strong", "", c.names));
      host.appendChild(put(el("div", "item " + c.severity), top,
        el("p", "", (c.travel ? "The fair days do not overlap, but travel or set-up days do: " : "Fair days overlap: ") + range(c.from, c.to) + "."),
        el("p", "", c.says)));
    });
    var live = state.fairs.filter(function (f) { return f.status !== "rejected" && f.status !== "withdrawn"; }).length;
    var dated = live - state.unchecked.length;
    if (!state.clashes.length) {
      host.appendChild(el("p", "empty", dated < 2
        ? "Nothing to compare yet: a clash needs two fairs with dates."
        : "No overlap found from today on, among the " + dated + " fairs that have dates."));
    }
    if (state.unchecked.length) {
      host.appendChild(put(el("div", "item unknown"), put(el("p", "top"), el("span", "chip unknown", "Not checked"), el("strong", "", state.unchecked.join(", "))),
        el("p", "", "No dates recorded, so a clash with these would not show here.")));
    }
  }

  function fact(name, value) { return put(el("div"), el("dt", "", name), el("dd", "", value)); }

  function statusOptions(select) {
    select.replaceChildren();
    state.statuses.forEach(function (s) {
      var o = el("option", "", s[1]);
      o.value = s[0];
      select.appendChild(o);
    });
  }

  function tick(text, on, onChange) {
    var box = el("input");
    box.type = "checkbox";
    box.checked = on;
    box.addEventListener("change", function () { onChange(box.checked); });
    return put(el("label", "tick"), box, el("span", "", text));
  }

  var JURY = { unknown: "Not known yet", none: "No jury", photos: "Jury, from photos or a form", samples: "Jury, from samples" };

  // Dates that have passed are no longer a guess about the future.
  function settled(f) { return f.confirmed || (f.ends && f.ends < state.today); }

  function card(f) {
    var box = el("article", "fair");
    box.id = "fair-" + f.id;
    box.tabIndex = -1;
    put(box, el("h4", "", f.name), el("p", "where", f.city || "City not recorded"));

    var label = el("label", "hint", "Status");
    label.htmlFor = "status-" + f.id;
    var select = el("select");
    select.id = "status-" + f.id;
    statusOptions(select);
    select.value = f.status;
    select.addEventListener("change", function () { change(f, { status: select.value }); });
    var last = f.history[f.history.length - 1];
    put(box, put(el("div", "state"), label, select),
      el("p", "hint", f.history.length > 1
        ? "Recorded: " + f.history.map(function (h) { return labelOf(h.status) + " " + day(h.recorded); }).join("; ")
        : "Recorded " + day(last.recorded)));

    var guess = settled(f) ? "" : " (not confirmed)";
    var facts = put(el("dl"),
      fact("Fair", f.starts ? range(f.starts, f.ends) + guess : "dates not recorded"),
      fact("Days needed", f.daysBefore + " before, " + f.daysAfter + " after"),
      fact("Applications open", f.opens ? day(f.opens) + guess : "not recorded"),
      fact("Applications close", f.closes ? day(f.closes) + guess : "not recorded"),
      fact("Selection", JURY[f.jury] + (f.juryNeeds ? ": " + f.juryNeeds : "")),
      f.jury === "samples" ? fact("Samples due", day(f.samplesDue)) : null,
      fact("Stall fee quoted", money(f.stallFee)),
      fact("Pay by", day(f.payBy)),
      f.status === "rejected" || f.status === "withdrawn" ? fact("Money not returned", money(f.notReturned)) : null);
    if (f.applyAt) {
      var at = fact("Where to apply", "");
      if (/^https?:\/\/\S+$/i.test(f.applyAt)) {
        var a = el("a", "", f.applyAt);
        a.href = f.applyAt;
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        at.lastChild.appendChild(a);
      } else at.lastChild.textContent = f.applyAt;
      facts.appendChild(at);
    }
    if (f.log) {
      put(facts, fact("Sales at the fair", money(f.log.sales)), fact("Orders afterwards", money(f.log.later)),
        fact("Leads", f.log.leads === null ? "not recorded" : String(f.log.leads)));
      if (f.log.note) facts.appendChild(fact("Next time", f.log.note));
    }
    if (f.notes) facts.appendChild(fact("Notes", f.notes));
    box.appendChild(facts);

    if (f.jury === "samples") box.appendChild(tick("Samples sent", f.samplesSent, function (on) { change(f, { samplesSent: on }); }));
    f.documents.forEach(function (d, i) {
      box.appendChild(tick(d.name, d.ready, function (on) {
        change(f, { documents: f.documents.map(function (x, j) { return j === i ? { name: x.name, ready: on } : x; }) });
      }));
    });
    if (!f.documents.length) box.appendChild(el("p", "hint", "No document list is recorded."));

    var row = put(el("div", "btnrow"), button("Edit", function () { openFair(f); }));
    if (f.status === "paid" && f.starts && f.starts <= state.today) {
      row.appendChild(button(f.log ? "Edit sales and costs" : "Record sales and costs", function () { openLog(f); }));
    }
    row.appendChild(button("Delete", function () {
      if (!window.confirm("Delete " + f.name + (f.log ? " and its sales and costs" : "") + "? This cannot be undone. If you only decided against it, set the status to Not going instead.")) return;
      api("DELETE", "api/fair?id=" + f.id + "&rev=" + f.rev).then(load).then(function () { flash("Deleted: " + f.name + "."); })
        .catch(function (err) { load().catch(function () {}).then(function () { trouble(err); }); });
    }));
    box.appendChild(row);
    return box;
  }

  function labelOf(status) {
    return state.statuses.filter(function (s) { return s[0] === status; })[0][1];
  }

  function drawCards() {
    var host = byId("cards"), groups = [["Coming up", []], ["Over", []], ["Not selected or not going", []]];
    state.fairs.slice().sort(function (a, b) { return (a.starts || "9") < (b.starts || "9") ? -1 : 1; }).forEach(function (f) {
      var g = f.status === "rejected" || f.status === "withdrawn" ? 2 : f.ends && f.ends < state.today ? 1 : 0;
      groups[g][1].push(f);
    });
    host.replaceChildren();
    if (!state.fairs.length) host.appendChild(el("p", "empty", "No fairs recorded yet."));
    groups.forEach(function (g) {
      if (!g[1].length) return;
      host.appendChild(el("h3", "", g[0] + " (" + g[1].length + ")"));
      g[1].forEach(function (f) { host.appendChild(card(f)); });
    });
  }

  /* ---------- calendar: six months across ---------- */

  function utc(date) { return Date.parse(date + "T00:00:00Z") / 864e5; }

  function drawCalendar() {
    var y = Number(state.today.slice(0, 4)), m = Number(state.today.slice(5, 7)) - 1 + calShift;
    var first = Date.UTC(y, m, 1) / 864e5, end = Date.UTC(y, m + 6, 1) / 864e5, span = end - first;
    var host = byId("calendar"), heads = el("div", "months"), hidden = [];
    host.replaceChildren(heads);

    // from and to are whole days, both included. Positions go through the CSSOM: the page's policy blocks style attributes.
    function place(node, from, to) {
      var a = Math.max(from, first), b = Math.min(to + 1, end);
      if (b <= a) return null;
      node.style.left = (a - first) / span * 100 + "%";
      if (!node.classList.contains("now")) node.style.width = (b - a) / span * 100 + "%";
      return node;
    }
    for (var i = 0; i < 6; i++) {
      var d = new Date(Date.UTC(y, m + i, 1)), next = Date.UTC(y, m + i + 1, 1) / 864e5;
      var name = MONTHS[d.getUTCMonth()] + (i > 0 && d.getUTCMonth() === 0 ? " " + d.getUTCFullYear() : "");
      heads.appendChild(place(el("span", "", name), d / 864e5, next - 1));
      if (i === 0) byId("cal-title").textContent = "Calendar from " + MONTHS[d.getUTCMonth()] + " " + d.getUTCFullYear();
    }

    var clashing = {};
    state.clashes.forEach(function (c) { c.fairs.forEach(function (id) { clashing[id] = true; }); });
    var rows = 0;
    state.fairs.filter(function (f) { return f.status !== "rejected" && f.status !== "withdrawn"; })
      .sort(function (a, b) { return (a.starts || a.closes || "9") < (b.starts || b.closes || "9") ? -1 : 1; })
      .forEach(function (f) {
        var bars = [];
        if (f.opens || f.closes) bars.push(place(el("i", "bar window"), utc(f.opens || f.closes), utc(f.closes || f.opens)));
        if (f.starts) {
          bars.push(place(el("i", "bar away"), utc(f.starts) - f.daysBefore, utc(f.ends) + f.daysAfter));
          bars.push(place(el("i", "bar fair-bar"), utc(f.starts), utc(f.ends)));
        }
        bars = bars.filter(Boolean);
        if (!bars.length) { hidden.push(f.name + (f.starts || f.opens || f.closes ? "" : " (no dates)")); return; }
        rows++;
        var track = el("div", "track");
        bars.forEach(function (b) { track.appendChild(b); });
        var now = place(el("i", "bar now"), utc(state.today), utc(state.today));
        if (now) track.appendChild(now);
        host.appendChild(put(el("div", "calrow"),
          put(el("p"), el("strong", "", f.name + " "), el("span", "chip" + (clashing[f.id] ? " booked" : ""), labelOf(f.status) + (clashing[f.id] ? " · dates overlap" : ""))),
          el("p", "", "Apply: " + (f.opens ? day(f.opens) : "opening date not recorded") + " to " + (f.closes ? day(f.closes) : "closing date not recorded") + "."),
          el("p", "", "Fair: " + (f.starts ? range(f.starts, f.ends) : "dates not recorded") + "." + (settled(f) ? "" : " Dates not confirmed.")),
          track));
      });
    if (!rows) host.appendChild(el("p", "empty", "No fair or application window falls in these six months."));
    var missing = byId("cal-missing");
    missing.replaceChildren();
    if (hidden.length) missing.appendChild(el("p", "empty", "Not in these six months: " + hidden.join(", ") + "."));
  }
  byId("cal-back").addEventListener("click", function () { calShift -= 3; drawCalendar(); });
  byId("cal-on").addEventListener("click", function () { calShift += 3; drawCalendar(); });
  byId("cal-now").addEventListener("click", function () { calShift = 0; drawCalendar(); });

  /* ---------- ranking ---------- */

  function drawRanking() {
    var r = state.ranking, by = byId("rank-by").value;
    byId("coverage").textContent = r.finished
      ? "This covers " + r.counted + " of the " + plural(r.finished, "finished fair", "finished fairs") + " you marked as paid."
      : "Nothing to rank yet: no fair marked as paid is over.";
    byId("per100-head").textContent = "Kept per " + (state.currency === "PHP" ? "₱" : state.currency ? "₹" : "") + "100 spent on the fair";
    byId("rank-wrap").hidden = !r.rows.length;
    var body = byId("rank-table").tBodies[0], heads = byId("rank-table").tHead.rows[0].cells;
    body.replaceChildren();
    r.rows.slice().sort(function (a, b) { return (a[by] || 1e9) - (b[by] || 1e9); }).forEach(function (row) {
      var name = put(el("td"), el("strong", "", row.name));
      var sign = row.kept.charAt(0) === "-" ? ["lost", "Lost money"] : /^0\.00$/.test(row.kept) ? ["", "Broke even"] : ["kept", "Kept money"];
      put(name, el("span", "chip " + sign[0], sign[1]),
        el("span", "hint", (row.city ? row.city + ". " : "") + plural(row.years.length, "edition", "editions") + ": " + row.years.join(", ") + ", " + plural(row.total.days, "day", "days") + " away."));
      row.notes.forEach(function (n) { name.appendChild(el("span", "hint", n)); });
      var tr = put(el("tr"), el("td", "num", row[by] ? String(row[by]) : "–"), name,
        el("td", "num", money(row.kept)), el("td", "num", row.per100 === null ? "no fair costs" : money(row.per100)), el("td", "num", money(row.perDay)),
        el("td", "num", money(row.total.income)), el("td", "num", money(row.total.goods)), el("td", "num", money(row.total.fairCosts)), el("td", "num", row.leads === null ? "not recorded" : String(row.leads)));
      Array.prototype.forEach.call(tr.cells, function (c, i) { c.setAttribute("data-label", heads[i].textContent + ": "); }); // shown when a phone stacks the row
      body.appendChild(tr);
    });

    function list(host, title, items, lineOf) {
      host.replaceChildren();
      if (!items.length) return;
      var ul = el("ul", "plain");
      items.forEach(function (x) { ul.appendChild(el("li", "", lineOf(x))); });
      put(host, el("h3", "", title), ul);
    }
    list(byId("left-out"), "Not ranked", r.leftOut, function (x) { return x.name + ", " + day(x.starts) + ": " + x.why + "."; });
    list(byId("not-done"), "Applied for and not done: " + money(r.lost) + " not returned", r.notDone, function (x) {
      return x.name + (x.starts ? ", " + day(x.starts) : "") + (x.why ? ": " + x.why + ", so the total above is too low" : "") + ".";
    });
  }
  byId("rank-by").addEventListener("change", drawRanking);

  /* ---------- forms ---------- */

  var FAIR_TEXT = ["name", "city", "applyAt", "starts", "ends", "opens", "closes", "jury", "juryNeeds", "samplesDue", "payBy", "status", "notes"];
  var FAIR_MONEY = ["stallFee", "notReturned"];
  var LOG_MONEY = ["sales", "later", "goods", "stall", "travel", "other"];

  function closeForms() {
    editing = null;
    byId("fair-form").hidden = byId("log-form").hidden = true;
  }
  function openForm(form) {
    show("fairs");
    byId("fair-form").hidden = form !== "fair-form";
    byId("log-form").hidden = form !== "log-form";
    byId(form).querySelector(".formerror").hidden = true;
    byId(form + "-title").focus();
    byId(form).scrollIntoView();
  }
  function amountOrNull(id) { return byId(id).value.trim() || null; }
  // A number box holding something that is not a number reads as "", which must not pass for "left empty".
  function whole(id, name, blank) {
    var box = byId(id);
    if (box.validity.badInput || (box.value !== "" && !/^\d+$/.test(box.value))) throw new Error(name + " must be a whole number, 0 or more.");
    return box.value === "" ? blank : Number(box.value);
  }
  function dates(form) {
    form.querySelectorAll("input[type=date]").forEach(function (box) {
      if (box.validity.badInput) throw new Error("One date is only partly filled in: complete it or clear it.");
    });
  }

  function showParts() {
    byId("samples-row").hidden = byId("f-jury").value !== "samples";
    var s = byId("f-status").value;
    byId("notReturned-field").hidden = s !== "rejected" && s !== "withdrawn";
  }
  byId("f-jury").addEventListener("change", showParts);
  byId("f-status").addEventListener("change", showParts);

  function openFair(f) {
    var blank = { id: 0, rev: 0, daysBefore: "", daysAfter: "", jury: "unknown", status: "considering", documents: [], history: [], log: null };
    editing = f || blank;
    byId("fair-form").reset();
    statusOptions(byId("f-status"));
    FAIR_TEXT.forEach(function (k) { byId("f-" + k).value = editing[k] || ""; });
    FAIR_MONEY.forEach(function (k) { byId("f-" + k).value = editing[k] || ""; });
    byId("f-daysBefore").value = editing.daysBefore;
    byId("f-daysAfter").value = editing.daysAfter;
    byId("f-confirmed").checked = !!editing.confirmed;
    byId("f-samplesSent").checked = !!editing.samplesSent;
    byId("f-documents").value = editing.documents.map(function (d) { return d.name; }).join("\n");
    byId("fair-form-title").textContent = f ? "Edit " + f.name : "Add a fair";
    showParts();
    openForm("fair-form");
  }
  byId("add").addEventListener("click", function () { openFair(null); });

  function readFair() {
    dates(byId("fair-form"));
    var f = { id: editing.id, rev: editing.rev, history: [], log: editing.log };
    FAIR_TEXT.forEach(function (k) { f[k] = byId("f-" + k).value; });
    f.stallFee = amountOrNull("f-stallFee");
    f.notReturned = byId("notReturned-field").hidden ? null : amountOrNull("f-notReturned");
    f.daysBefore = whole("f-daysBefore", "Days needed before", null);
    f.daysAfter = whole("f-daysAfter", "Days needed after", null);
    // No guess here: a one-day haat saved as 1 + 1 travel days reads as 3 days away, a third of its true kept per day.
    if (f.daysBefore === null || f.daysAfter === null) throw new Error("Fill in the days needed before and after the fair: type 0 for a fair in your own town. They count in clashes and in money kept per day away.");
    f.confirmed = byId("f-confirmed").checked;
    f.samplesSent = byId("f-samplesSent").checked;
    if (f.jury !== "samples") { f.samplesDue = ""; f.samplesSent = false; }
    // A line that is unchanged keeps its tick.
    var ready = {};
    editing.documents.forEach(function (d) { ready[d.name] = d.ready; });
    f.documents = byId("f-documents").value.split("\n").map(function (s) { return s.trim(); }).filter(Boolean)
      .map(function (name) { return { name: name, ready: !!ready[name] }; });
    return f;
  }

  function openLog(f) {
    editing = f;
    var log = f.log || {};
    byId("log-form").reset();
    LOG_MONEY.forEach(function (k) { byId("l-" + k).value = log[k] || ""; });
    byId("l-leads").value = log.leads === null || log.leads === undefined ? "" : log.leads;
    byId("l-note").value = log.note || "";
    byId("log-form-title").textContent = "Sales and costs: " + f.name + ", " + day(f.starts);
    byId("quoted").textContent = f.stallFee ? "You recorded a quote of " + money(f.stallFee) + ". Enter what you really paid." : "";
    byId("log-clear").hidden = !f.log;
    openForm("log-form");
  }

  function readLog() {
    var log = { leads: whole("l-leads", "Leads", null), note: byId("l-note").value };
    LOG_MONEY.forEach(function (k) { log[k] = amountOrNull("l-" + k); });
    return Object.assign({}, editing, { log: log });
  }

  function onSubmit(formId, read, done) {
    var form = byId(formId);
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var problem = form.querySelector(".formerror"), submit = form.querySelector("[type=submit]");
      problem.hidden = true;
      submit.disabled = true;
      Promise.resolve().then(read).then(function (fair) { return save(fair, done); }).then(function (saved) {
        closeForms();
        openCard(saved.id);
        flash(done);
      }).catch(function (err) {
        problem.textContent = err.message;
        problem.hidden = false;
        if (err.status === 409) return load().catch(function () {});
      }).then(function () { submit.disabled = false; });
    });
    form.querySelector("[data-cancel]").addEventListener("click", closeForms);
  }
  onSubmit("fair-form", readFair, "Saved.");
  onSubmit("log-form", readLog, "Saved. See Which fairs paid.");

  byId("log-clear").addEventListener("click", function () {
    if (!window.confirm("Remove the sales and costs of " + editing.name + "? The fair stays, and drops out of the ranking.")) return;
    var f = editing;
    closeForms();
    change(f, { log: null });
  });

  byId("currency").addEventListener("change", function () {
    api("PUT", "api/currency", { currency: byId("currency").value }).then(load).catch(function (err) {
      byId("currency").value = state.currency;
      trouble(err);
    });
  });

  // A page left open overnight must not keep yesterday's "today".
  document.addEventListener("visibilitychange", function () { if (!document.hidden) load().catch(trouble); });
  window.addEventListener("focus", function () { if (state) load().catch(trouble); });

  load().catch(trouble);
})();
