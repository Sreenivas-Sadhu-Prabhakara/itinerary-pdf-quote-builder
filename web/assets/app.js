/* Itinerary-to-quote builder — the local interface.
 *
 * Every figure shown here was computed by the server from integer minor units.
 * This file does no money arithmetic at all: it sends what the operator typed,
 * as a string, and redraws from the document the server builds. That is why a
 * total in the browser can never disagree with a total on the printed quote.
 */
(function () {
  "use strict";

  var state = null;      // /api/state
  var current = null;    // { quote, document }
  var options = {};      // select lists, from the server
  var editingDay = null;
  var editingItem = null;

  var $ = function (id) { return document.getElementById(id); };

  function flash(message, level) {
    var box = $("flash");
    box.textContent = message;
    box.setAttribute("data-level", level || "");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var init = { method: method, headers: { "Accept": "application/json" } };
    if (body !== undefined) {
      init.headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    return fetch(path, init).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (payload) {
        if (!response.ok) {
          throw new Error(payload.error || ("the request failed with status " + response.status));
        }
        return payload;
      });
    });
  }

  function fill(select, list, value) {
    select.textContent = "";
    (list || []).forEach(function (option) {
      var node = document.createElement("option");
      node.value = option.value;            // always explicit: never the label
      node.textContent = option.label;
      if (option.note) { node.title = option.note; }
      select.appendChild(node);
    });
    if (value !== undefined && value !== null) { select.value = value; }
  }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) { node.className = className; }
    if (text !== undefined && text !== null) { node.textContent = text; }
    return node;
  }

  // Minor units are turned into text by string surgery, not by dividing: this
  // file does no money arithmetic, so a form field can never show a figure the
  // server would not recognise.
  function minorToText(minor) {
    if (!minor) { return ""; }
    var digits = String(Math.abs(minor));
    while (digits.length < 3) { digits = "0" + digits; }
    return (minor < 0 ? "-" : "") + digits.slice(0, -2) + "." + digits.slice(-2);
  }

  function coverageChip(coverage) {
    var map = {
      "included": ["included", "Included"],
      "excluded": ["excluded", "Not included"],
      "not-addressed": ["unaddressed", "Not addressed"]
    };
    var pair = map[coverage] || ["unaddressed", coverage];
    return el("span", "cov " + pair[0], pair[1]);
  }

  /* ---------- loading ---------- */

  function loadState() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      options = payload.options || {};
      $("data-file").textContent = payload.dataFile;
      $("data-file").title = "Your quotes are stored in " + payload.dataFile;
      $("rounding-note").textContent = payload.roundingRule;
      $("tax-tool-link").href = payload.taxToolLink;
      fill($("new-currency"), options.currency, "INR");
      fill($("q-currency"), options.currency);
      fill($("i-coverage"), options.coverage, "included");
      fill($("i-basis"), options.basis, "no-charge");
      fill($("i-applies"), options.appliesTo, "all-guests");
      fill($("t-regime"), options.regime);
      fill($("t-mode"), options.mode);
      fill($("t-treatment"), options.treatment);
      fill($("s-channel"), options.channel, "whatsapp");
      renderQuotes();
      renderOperator();
      syncItemFields();
      syncTaxFields();
    });
  }

  function loadQuote(id) {
    if (!id) {
      current = null;
      renderQuote();
      return Promise.resolve();
    }
    return api("GET", "/api/quote?id=" + encodeURIComponent(id)).then(function (payload) {
      current = payload;
      try { window.localStorage.setItem("itinerary-quote", id); } catch (e) { /* private mode */ }
      renderQuote();
    });
  }

  function reload() {
    var id = current && current.quote ? current.quote.id : null;
    return loadState().then(function () { return loadQuote(id); });
  }

  /* ---------- the quote list ---------- */

  function renderQuotes() {
    var body = $("quotes-table").querySelector("tbody");
    body.textContent = "";
    var list = state.quotes || [];
    $("quotes-empty").hidden = list.length > 0;
    $("quotes-table").hidden = list.length === 0;

    list.forEach(function (summary) {
      var row = document.createElement("tr");
      row.appendChild(el("td", "mono", summary.reference));
      row.appendChild(el("td", null, summary.title));
      row.appendChild(el("td", null, summary.lead || "—"));
      row.appendChild(el("td", "num", String(summary.days)));
      row.appendChild(el("td", "num", summary.total));
      var status = el("td");
      status.appendChild(stampNode(summary.status, summary.stamp));
      if (summary.toResolve > 0) {
        status.appendChild(el("span", "sub2", summary.toResolve + " to resolve"));
      }
      row.appendChild(status);
      row.appendChild(el("td", "mono", summary.sentMarks > 0 ? String(summary.sentMarks) + "×" : "no"));

      var acts = el("td");
      var open = el("button", "mini", "Open");
      open.addEventListener("click", function () {
        $("quote-picker").value = summary.id;
        loadQuote(summary.id).then(function () { showTab("itinerary"); });
      });
      var remove = el("button", "mini danger", "Delete");
      remove.addEventListener("click", function () {
        if (!window.confirm("Delete " + summary.reference + "? Its record of what was sent goes with it.")) { return; }
        api("DELETE", "/api/quote?id=" + encodeURIComponent(summary.id))
          .then(function () { current = null; return loadState(); })
          .then(function () { flash("Quote deleted.", "ok"); renderQuote(); })
          .catch(function (err) { flash(err.message, "bad"); });
      });
      acts.appendChild(open);
      acts.appendChild(document.createTextNode(" "));
      acts.appendChild(remove);
      row.appendChild(acts);
      body.appendChild(row);
    });

    var picker = $("quote-picker");
    var stored = null;
    try { stored = window.localStorage.getItem("itinerary-quote"); } catch (e) { stored = null; }
    var pick = (current && current.quote && current.quote.id) || stored;
    fill(picker, list.map(function (s) {
      return { value: s.id, label: s.reference + " — " + s.title };
    }));
    if (list.length === 0) {
      fill(picker, [{ value: "", label: "No quotes yet" }]);
    } else if (pick && list.some(function (s) { return s.id === pick; })) {
      picker.value = pick;
    }
  }

  function stampNode(status, stamp) {
    if (status === "ready") { return el("span", "stamp ready", "Ready to send"); }
    return el("span", "stamp", stamp || "DRAFT");
  }

  /* ---------- one quote ---------- */

  function renderQuote() {
    var hasQuote = !!(current && current.quote);
    ["itinerary", "price", "review"].forEach(function (name) {
      var panel = $("panel-" + name);
      if (!hasQuote && !panel.hidden) { panel.hidden = true; }
    });
    var statusBox = $("quote-status");
    statusBox.textContent = "";
    if (!hasQuote) {
      statusBox.appendChild(el("span", "empty", "No quote picked"));
      return;
    }
    var q = current.quote, doc = current.document;
    statusBox.appendChild(stampNode(doc.status, doc.stamp));

    $("q-title").value = q.title || "";
    $("q-reference").value = q.reference || "";
    $("q-lead").value = q.party.leadName || "";
    $("q-phone").value = q.party.phone || "";
    $("q-email").value = q.party.email || "";
    $("q-adults").value = q.party.adults;
    $("q-children").value = q.party.children;
    $("q-currency").value = q.currency;
    $("q-valid").value = q.validUntil || "";
    $("q-terms").value = (q.terms || []).join("\n");
    $("print-link").href = "print.html?quote=" + encodeURIComponent(q.id);

    renderDays();
    renderLines();
    renderTax();
    renderFindings();
    renderPrepared();
    renderSentMarks();
  }

  function renderDays() {
    var host = $("days");
    host.textContent = "";
    var days = current.document.days || [];
    $("days-empty").hidden = days.length > 0;

    days.forEach(function (day) {
      var card = el("div", "dayblock");
      var header = document.createElement("header");
      header.appendChild(el("span", "daynum", day.dayLabel));
      header.appendChild(el("h3", null, day.title));
      if (day.date) { header.appendChild(el("span", "when", day.date)); }
      header.appendChild(el("span", "sp"));

      var edit = el("button", "mini", "Edit");
      edit.addEventListener("click", function () { startDayEdit(day); });
      var earlier = el("button", "mini", "↑");
      earlier.title = "Move a day earlier";
      earlier.addEventListener("click", function () { moveDay(day, -1); });
      var later = el("button", "mini", "↓");
      later.title = "Move a day later";
      later.addEventListener("click", function () { moveDay(day, 1); });
      var remove = el("button", "mini danger", "Delete");
      remove.addEventListener("click", function () {
        if (!window.confirm("Delete " + day.dayLabel + " and everything in it?")) { return; }
        api("DELETE", "/api/day?quote=" + encodeURIComponent(current.quote.id) + "&id=" + encodeURIComponent(day.id))
          .then(function (payload) { current = payload; renderQuote(); return loadState(); })
          .catch(function (err) { flash(err.message, "bad"); });
      });
      [edit, earlier, later, remove].forEach(function (button) {
        header.appendChild(button);
        header.appendChild(document.createTextNode(" "));
      });
      card.appendChild(header);
      if (day.summary) { card.appendChild(el("p", "sum", day.summary)); }

      var list = document.createElement("ul");
      [].concat(day.included, day.excluded, day.notAddressed).forEach(function (item) {
        list.appendChild(itemRow(day, item));
      });
      card.appendChild(list);

      var subtotal = el("div", "subtotal");
      subtotal.appendChild(el("span", null, day.pricedItems + (day.pricedItems === 1 ? " priced item" : " priced items")));
      subtotal.appendChild(el("span", null, day.subtotal));
      card.appendChild(subtotal);
      host.appendChild(card);
    });

    fill($("i-day"), days.map(function (day) {
      return { value: day.id, label: day.dayLabel + " — " + day.title };
    }));
    if (days.length === 0) { fill($("i-day"), [{ value: "", label: "Add a day block first" }]); }
  }

  function itemRow(day, item) {
    var row = document.createElement("li");
    row.appendChild(coverageChip(item.coverage));
    row.appendChild(el("span", "lbl", item.label));
    if (item.priced) { row.appendChild(el("span", "money", item.amount)); }
    if (item.detail) { row.appendChild(el("span", "src", item.detail)); }
    if (item.derivation) { row.appendChild(el("span", "deriv", item.derivation)); }
    if (item.derivedFrom) { row.appendChild(el("span", "src", "From: " + item.derivedFrom)); }

    var acts = el("span", "src");
    var edit = el("button", "mini", "Edit");
    edit.addEventListener("click", function () { startItemEdit(day, item); });
    var remove = el("button", "mini danger", "Delete");
    remove.addEventListener("click", function () {
      api("DELETE", "/api/item?quote=" + encodeURIComponent(current.quote.id) +
        "&day=" + encodeURIComponent(day.id) + "&id=" + encodeURIComponent(item.id))
        .then(function (payload) { current = payload; renderQuote(); return loadState(); })
        .catch(function (err) { flash(err.message, "bad"); });
    });
    acts.appendChild(edit);
    acts.appendChild(document.createTextNode(" "));
    acts.appendChild(remove);
    row.appendChild(acts);
    return row;
  }

  function moveDay(day, delta) {
    var raw = current.quote.days.filter(function (d) { return d.id === day.id; })[0];
    if (!raw) { return; }
    var target = raw.fromDay + delta;
    if (target < 1) { return; }
    api("POST", "/api/day/move?quote=" + encodeURIComponent(current.quote.id) +
      "&id=" + encodeURIComponent(day.id) + "&fromDay=" + target)
      .then(function (payload) { current = payload; renderQuote(); return loadState(); })
      .catch(function (err) { flash(err.message, "bad"); });
  }

  /* ---------- price lines ---------- */

  function renderLines() {
    var doc = current.document;
    var body = $("lines-table").querySelector("tbody");
    body.textContent = "";
    var lines = doc.lines || [];
    $("lines-empty").hidden = lines.length > 0;
    $("lines-table").hidden = lines.length === 0;

    lines.forEach(function (line) {
      var row = document.createElement("tr");
      row.appendChild(el("td", "mono", line.dayLabel));
      var label = el("td", null, line.label);
      if (line.derivedFrom) { label.appendChild(el("span", "sub2", "From: " + line.derivedFrom)); }
      row.appendChild(label);
      var coverage = el("td");
      coverage.appendChild(coverageChip(line.coverage));
      if (!line.inPackage) { coverage.appendChild(el("span", "sub2", "not in the total")); }
      row.appendChild(coverage);
      row.appendChild(el("td", "mono", line.derivation));
      row.appendChild(el("td", "num", line.amount));
      body.appendChild(row);
    });

    $("total-figure").textContent = doc.totals.grandTotal;
    $("total-note").textContent = doc.totals.reconcileNote;

    var table = $("totals-table");
    table.textContent = "";
    var rows = [
      ["Package price (" + doc.totals.includedLineCount + " included " +
        (doc.totals.includedLineCount === 1 ? "line" : "lines") + ")", doc.totals.package, "sub"]
    ];
    if (doc.totals.excludedPricedCount > 0) {
      rows.push(["Shown but not included (" + doc.totals.excludedPricedCount + ")", doc.totals.excludedPriced, "sub"]);
    }
    rows.push([doc.totals.tax.label + taxSuffix(doc.totals.tax), doc.totals.tax.state === "computed" ? doc.totals.tax.amount : "—", "sub"]);
    rows.push(["Total", doc.totals.grandTotal, "total"]);
    if (doc.totals.perPax) { rows.push(["Per guest", doc.totals.perPax, "sub"]); }
    rows.forEach(function (spec) {
      var row = document.createElement("tr");
      row.className = spec[2];
      row.appendChild(el("td", null, spec[0]));
      row.appendChild(el("td", "num", spec[1]));
      table.appendChild(row);
    });
    if (doc.totals.perPaxNote) {
      var note = document.createElement("tr");
      note.className = "sub";
      var cell = el("td", null, doc.totals.perPaxNote);
      cell.colSpan = 2;
      note.appendChild(cell);
      table.appendChild(note);
    }
  }

  function taxSuffix(tax) {
    if (tax.state === "not-computed") { return " — NOT VERIFIED, not in the total"; }
    if (tax.state === "not-applicable") { return " — none applies"; }
    return "";
  }

  /* ---------- the tax parameters ---------- */

  function renderTax() {
    var q = current.quote, tax = current.document.totals.tax;
    $("t-regime").value = q.tax.regime;
    $("t-mode").value = q.tax.mode;
    $("t-treatment").value = q.tax.treatment;
    $("t-rate").value = minorToText(q.tax.rateBasisPoints);
    $("t-threshold").value = minorToText(q.tax.thresholdMinor);
    $("t-flat").value = minorToText(q.tax.flatMinor);
    $("t-pax").value = (q.tax.taxablePax === null || q.tax.taxablePax === undefined) ? "" : String(q.tax.taxablePax);
    $("t-pax-note").value = q.tax.paxNote || "";
    $("t-source").value = q.tax.sourceNote || "";
    $("t-effective").value = q.tax.effectiveFrom || "";
    $("t-none-reason").value = q.tax.noneReason || "";
    $("t-instrument").textContent = tax.instrument;
    $("tax-warning").textContent = tax.derivation;
    $("tax-confirmation").textContent = tax.confirmation ||
      "These figures are not confirmed, so this quote is a DRAFT.";

    var blockers = $("tax-blockers");
    blockers.textContent = "";
    (tax.blockers || []).forEach(function (text) {
      var row = document.createElement("li");
      row.className = "must-resolve";
      row.appendChild(el("p", "msg", text));
      blockers.appendChild(row);
    });
    $("confirm-tax").disabled = (tax.blockers || []).length > 0;
    syncTaxFields();
  }

  function syncTaxFields() {
    var regime = $("t-regime").value;
    var mode = $("t-mode").value;
    var none = regime === "none";
    $("t-none-field").hidden = !none;
    $("t-percent-fields").hidden = none || mode !== "percent-of-base";
    $("t-flat-fields").hidden = none || mode !== "flat-per-passenger";
  }

  /* ---------- review ---------- */

  function renderFindings() {
    var host = $("findings");
    host.textContent = "";
    var findings = current.document.findings || [];
    $("findings-empty").hidden = findings.length > 0;
    findings.forEach(function (finding) {
      var row = document.createElement("li");
      row.className = finding.severity;
      row.appendChild(el("span", "sev", finding.severity.replace("-", " ")));
      row.appendChild(el("span", "where", finding.where));
      row.appendChild(el("p", "msg", finding.message));
      row.appendChild(el("p", "act", finding.action));
      host.appendChild(row);
    });
  }

  function renderPrepared() {
    var prepared = current.quote.prepared;
    $("prepared-box").hidden = !prepared;
    if (!prepared) { return; }
    $("prepared-text").textContent = prepared.text;
    $("prepared-meta").textContent = "Prepared " + prepared.preparedOn +
      " — status: " + prepared.status + ". Nothing has been sent." +
      (prepared.shortened ? " The message is long, so the link carries a short form of it and the full text is above to copy." : "");
    $("prepared-warning").textContent = prepared.warning || "";
    var link = $("wa-link");
    if (prepared.link) {
      link.href = prepared.link;
      link.hidden = false;
    } else {
      link.removeAttribute("href");
      link.hidden = true;
    }
  }

  function renderSentMarks() {
    var host = $("sent-marks");
    host.textContent = "";
    (current.quote.sentMarks || []).forEach(function (mark) {
      host.appendChild(el("li", null,
        mark.markedOn + " — " + mark.channel + ", marked by " + mark.by +
        (mark.note ? " — " + mark.note : "")));
    });
  }

  function renderOperator() {
    var operator = state.operator || {};
    $("o-name").value = operator.name || "";
    $("o-tagline").value = operator.tagline || "";
    $("o-phone").value = operator.phone || "";
    $("o-email").value = operator.email || "";
    $("o-website").value = operator.website || "";
    $("o-address").value = operator.address || "";
    $("o-registry").value = operator.registry || "";
    $("o-accent").value = operator.accent || "";
  }

  /* ---------- editing ---------- */

  function startDayEdit(day) {
    var raw = current.quote.days.filter(function (d) { return d.id === day.id; })[0];
    if (!raw) { return; }
    editingDay = raw.id;
    $("d-from").value = raw.fromDay;
    $("d-to").value = raw.toDay;
    $("d-date").value = raw.date || "";
    $("d-title").value = raw.title || "";
    $("d-summary").value = raw.summary || "";
    $("day-form-heading").textContent = "Edit " + day.dayLabel;
    $("cancel-day").hidden = false;
    showTab("itinerary");
    $("d-title").focus();
  }

  function resetDayForm() {
    editingDay = null;
    $("d-title").value = "";
    $("d-summary").value = "";
    $("d-date").value = "";
    $("day-form-heading").textContent = "Add a day block";
    $("cancel-day").hidden = true;
  }

  function startItemEdit(day, item) {
    var raw = null;
    current.quote.days.forEach(function (d) {
      (d.items || []).forEach(function (i) { if (i.id === item.id) { raw = i; } });
    });
    if (!raw) { return; }
    editingItem = { day: day.id, id: raw.id };
    $("i-day").value = day.id;
    $("i-label").value = raw.label || "";
    $("i-detail").value = raw.detail || "";
    $("i-coverage").value = raw.coverage;
    $("i-basis").value = raw.basis;
    $("i-unit-amount").value = minorToText(raw.unitMinor);
    $("i-quantity").value = raw.quantity || 0;
    $("i-unit").value = raw.unit || "";
    $("i-applies").value = raw.appliesTo;
    $("i-derived").value = raw.derivedFrom || "";
    $("item-form-heading").textContent = "Edit “" + raw.label + "”";
    $("cancel-item").hidden = false;
    syncItemFields();
    showTab("itinerary");
    $("i-label").focus();
  }

  function resetItemForm() {
    editingItem = null;
    $("i-label").value = "";
    $("i-detail").value = "";
    $("i-unit-amount").value = "";
    $("i-quantity").value = 0;
    $("i-unit").value = "";
    $("i-derived").value = "";
    $("item-form-heading").textContent = "Add an item";
    $("cancel-item").hidden = true;
    syncItemFields();
  }

  function syncItemFields() {
    var basis = $("i-basis").value;
    $("i-pax-field").hidden = basis !== "per-pax";
    $("i-qty-field").hidden = basis !== "per-unit";
    $("i-unitname-row").hidden = basis !== "per-unit";
    var hints = {
      "no-charge": "no figure on this line",
      "per-group": "charged once for the whole party",
      "per-pax": "multiplied by the head count",
      "per-unit": "multiplied by the quantity"
    };
    $("i-unit-hint").textContent = hints[basis] || "";
    $("i-unit-amount").disabled = basis === "no-charge";
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    ["quotes", "itinerary", "price", "review", "branding"].forEach(function (tab) {
      $("panel-" + tab).hidden = tab !== name;
    });
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-tab") === name ? "true" : "false");
    });
  }

  /* ---------- wiring ---------- */

  function wire() {
    Array.prototype.forEach.call(document.querySelectorAll(".tabs button"), function (button) {
      button.addEventListener("click", function () {
        var name = button.getAttribute("data-tab");
        if (name !== "quotes" && name !== "branding" && !(current && current.quote)) {
          flash("Pick a quote first.", "bad");
          return;
        }
        flash("");
        showTab(name);
      });
    });

    $("quote-picker").addEventListener("change", function () {
      loadQuote($("quote-picker").value).catch(function (err) { flash(err.message, "bad"); });
    });

    $("new-quote").addEventListener("click", function () {
      api("POST", "/api/quote", { title: $("new-title").value, currency: $("new-currency").value })
        .then(function (created) {
          $("new-title").value = "";
          current = { quote: created, document: null };
          return loadState().then(function () { return loadQuote(created.id); });
        })
        .then(function () { flash("Quote started. Its tax line is unverified, so it is a DRAFT.", "ok"); showTab("itinerary"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("save-quote").addEventListener("click", function () {
      api("PUT", "/api/quote", {
        id: current.quote.id,
        title: $("q-title").value,
        reference: $("q-reference").value,
        currency: $("q-currency").value,
        leadName: $("q-lead").value,
        phone: $("q-phone").value,
        email: $("q-email").value,
        adults: parseInt($("q-adults").value, 10) || 0,
        children: parseInt($("q-children").value, 10) || 0,
        partyNote: "",
        validUntil: $("q-valid").value,
        terms: $("q-terms").value
      }).then(function () { return reload(); })
        .then(function () { flash("Saved.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("save-day").addEventListener("click", function () {
      api("PUT", "/api/day", {
        quote: current.quote.id,
        id: editingDay || "",
        fromDay: parseInt($("d-from").value, 10) || 0,
        toDay: parseInt($("d-to").value, 10) || 0,
        date: $("d-date").value,
        title: $("d-title").value,
        summary: $("d-summary").value
      }).then(function (payload) {
        current = payload;
        resetDayForm();
        renderQuote();
        return loadState();
      }).then(function () { flash("Day block saved.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });
    $("cancel-day").addEventListener("click", resetDayForm);

    $("save-item").addEventListener("click", function () {
      api("PUT", "/api/item", {
        quote: current.quote.id,
        day: $("i-day").value,
        id: editingItem ? editingItem.id : "",
        label: $("i-label").value,
        detail: $("i-detail").value,
        coverage: $("i-coverage").value,
        basis: $("i-basis").value,
        unitAmount: $("i-basis").value === "no-charge" ? "" : $("i-unit-amount").value,
        quantity: parseInt($("i-quantity").value, 10) || 0,
        unit: $("i-unit").value,
        appliesTo: $("i-applies").value,
        derivedFrom: $("i-derived").value
      }).then(function (payload) {
        current = payload;
        resetItemForm();
        renderQuote();
        return loadState();
      }).then(function () { flash("Item saved.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });
    $("cancel-item").addEventListener("click", resetItemForm);
    $("i-basis").addEventListener("change", syncItemFields);

    $("t-regime").addEventListener("change", syncTaxFields);
    $("t-mode").addEventListener("change", syncTaxFields);

    $("save-tax").addEventListener("click", function () {
      api("PUT", "/api/tax", {
        quote: current.quote.id,
        regime: $("t-regime").value,
        mode: $("t-mode").value,
        ratePercent: $("t-rate").value,
        threshold: $("t-threshold").value,
        treatment: $("t-treatment").value,
        flatAmount: $("t-flat").value,
        taxablePax: $("t-pax").value,
        paxNote: $("t-pax-note").value,
        effectiveFrom: $("t-effective").value,
        sourceNote: $("t-source").value,
        noneReason: $("t-none-reason").value
      }).then(function (payload) {
        current = payload;
        renderQuote();
        return loadState();
      }).then(function () { flash("Figures saved. They are not confirmed until you confirm them.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("confirm-tax").addEventListener("click", function () {
      api("POST", "/api/tax/confirm", { quote: current.quote.id, by: $("t-by").value })
        .then(function (payload) {
          current = payload;
          renderQuote();
          return loadState();
        }).then(function () {
          // A confirmed figure can still leave the quote DRAFT (e.g. dated before the Act its quote falls under).
          if (current.document.status === "ready") { flash("Figures confirmed. The DRAFT stamp is lifted on this quote.", "ok"); }
          else { flash("Figures confirmed, but this quote is still DRAFT. The tax line says why.", "bad"); }
        })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("prepare-wa").addEventListener("click", function () {
      api("POST", "/api/whatsapp?quote=" + encodeURIComponent(current.quote.id))
        .then(function (payload) {
          current.quote = payload.quote;
          renderPrepared();
          flash("Message prepared. Nothing has been sent — tap the link to send it yourself.", "ok");
        })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("copy-wa").addEventListener("click", function () {
      var text = $("prepared-text").textContent;
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function () {
          flash("Copied. Paste it wherever you like.", "ok");
        }, function () {
          flash("Could not copy: select the text above and copy it by hand.", "bad");
        });
        return;
      }
      flash("This browser will not copy for us: select the text above and copy it by hand.", "bad");
    });

    $("mark-sent").addEventListener("click", function () {
      api("POST", "/api/sent", {
        quote: current.quote.id,
        channel: $("s-channel").value,
        by: $("s-by").value,
        note: $("s-note").value
      }).then(function (payload) {
        current = payload;
        $("s-note").value = "";
        renderQuote();
        return loadState();
      }).then(function () { flash("Recorded as sent, in your own words.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    });

    $("save-operator").addEventListener("click", function () {
      api("PUT", "/api/operator", {
        name: $("o-name").value,
        tagline: $("o-tagline").value,
        phone: $("o-phone").value,
        email: $("o-email").value,
        website: $("o-website").value,
        address: $("o-address").value,
        registry: $("o-registry").value,
        accent: $("o-accent").value
      }).then(function (payload) {
        state = payload;
        renderOperator();
        renderQuotes();
        flash("Saved.", "ok");
      }).catch(function (err) { flash(err.message, "bad"); });
    });
  }

  wire();
  loadState().then(function () {
    var stored = null;
    try { stored = window.localStorage.getItem("itinerary-quote"); } catch (e) { stored = null; }
    var list = state.quotes || [];
    if (stored && list.some(function (s) { return s.id === stored; })) { return loadQuote(stored); }
    if (list.length > 0) { return loadQuote(list[0].id); }
    renderQuote();
    return null;
  }).catch(function (err) {
    flash("Could not load your quotes: " + err.message, "bad");
  });
})();
