/* The print view. It draws the document the server built and nothing else:
 * every figure here came from /api/document, so the paper and the screen
 * cannot disagree. Printing is the browser's own — there is no PDF library in
 * this tool.
 */
(function () {
  "use strict";

  var $ = function (id) { return document.getElementById(id); };

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) { node.className = className; }
    if (text !== undefined && text !== null) { node.textContent = text; }
    return node;
  }

  function fail(message) {
    var box = $("failure");
    box.textContent = message;
    box.hidden = false;
    $("bar-status").textContent = "Could not load the quote";
  }

  function quoteID() {
    var query = window.location.search.replace(/^\?/, "").split("&");
    for (var i = 0; i < query.length; i++) {
      var pair = query[i].split("=");
      if (pair[0] === "quote") { return decodeURIComponent(pair[1] || ""); }
    }
    return "";
  }

  function render(doc) {
    document.title = (doc.reference ? doc.reference + " — " : "") + doc.title;

    var operator = doc.operator || {};
    $("agency").textContent = operator.name || "Your agency — set your details in the builder";
    $("tagline").textContent = operator.tagline || "";
    var contact = [operator.phone, operator.email, operator.website, operator.address, operator.registry]
      .filter(function (line) { return line; }).join("\n");
    $("contact").textContent = contact;
    if (operator.accent) {
      document.documentElement.style.setProperty("--brand", operator.accent);
    }

    if (doc.stamp) {
      $("stamp-host").appendChild(el("div", "stamp-print", doc.stamp));
      $("bar-status").textContent = doc.stamp + " — confirm the tax figures in the builder to lift it.";
    } else {
      $("bar-status").textContent = "Ready to send.";
    }

    $("trip").textContent = doc.title;
    var ref = [];
    if (doc.reference) { ref.push("Quote " + doc.reference); }
    ref.push("prepared " + doc.preparedOn);
    if (doc.validUntil) { ref.push("valid until " + doc.validUntil); }
    $("refline").textContent = ref.join(" · ");

    var party = $("party");
    var facts = [
      ["Lead guest", doc.party.leadName || "—"],
      ["Party", doc.party.adults + (doc.party.adults === 1 ? " adult" : " adults") +
        (doc.party.children ? ", " + doc.party.children + (doc.party.children === 1 ? " child" : " children") : "")],
      ["Contact", doc.party.phone || doc.party.email || "—"],
      ["Currency", doc.currency]
    ];
    facts.forEach(function (fact) {
      var cell = el("div");
      cell.appendChild(el("div", "k", fact[0]));
      cell.appendChild(el("div", "v", fact[1]));
      party.appendChild(cell);
    });

    var host = $("days");
    (doc.days || []).forEach(function (day) {
      var block = el("div", "day");
      var heading = el("h3");
      heading.appendChild(el("span", "num", day.dayLabel + " "));
      heading.appendChild(document.createTextNode(day.title + " "));
      if (day.date) { heading.appendChild(el("span", "when", day.date)); }
      block.appendChild(heading);
      if (day.summary) { block.appendChild(el("p", "sum", day.summary)); }
      block.appendChild(group("Included", day.included, ""));
      block.appendChild(group("Not included", day.excluded, ""));
      block.appendChild(group("Not addressed — resolve before sending", day.notAddressed, "unaddressed"));
      var total = el("div", "daytotal");
      // The subtotal is the included items only, so a day whose only priced
      // item is one the guest pays themselves must not read as a day that
      // costs nothing.
      var pricedInPackage = (day.included || []).some(function (item) { return item.priced; });
      total.appendChild(el("span", null, pricedInPackage
        ? "Day subtotal — included items only"
        : "Nothing in the package price on this day"));
      total.appendChild(el("span", null, day.subtotal));
      block.appendChild(total);
      host.appendChild(block);
    });
    if ((doc.days || []).length === 0) {
      host.appendChild(el("p", null, "This quote has no itinerary yet."));
    }

    // An unaddressed item is also listed once at the foot, so a long quote
    // cannot bury it three pages back.
    var unaddressed = [];
    (doc.days || []).forEach(function (day) {
      (day.notAddressed || []).forEach(function (item) {
        unaddressed.push(day.dayLabel + " — " + item.label);
      });
    });
    if (unaddressed.length > 0) {
      var box = $("not-addressed");
      box.appendChild(el("h2", "section", "Not addressed by this quote"));
      box.appendChild(el("p", null, unaddressed.length === 1
        ? "This item is neither included in the price nor excluded from it. It is listed here rather than left out, because an item nobody has decided about is the one that gets argued about later."
        : "These " + unaddressed.length + " items are neither included in the price nor excluded from it. They are listed here rather than left out, because an item nobody has decided about is the one that gets argued about later."));
      var list = document.createElement("ul");
      unaddressed.forEach(function (line) { list.appendChild(el("li", null, line)); });
      box.appendChild(list);
    }

    var totals = doc.totals;
    var summary = $("summary");
    addRow(summary, "Package price — " + totals.includedLineCount + " included " +
      (totals.includedLineCount === 1 ? "line" : "lines"), totals.package, "");
    if (totals.excludedPricedCount > 0) {
      addRow(summary, "Shown but not included — " + totals.excludedPricedCount +
        (totals.excludedPricedCount === 1 ? " line, payable by the guest" : " lines, payable by the guest"),
        totals.excludedPriced, "muted");
    }
    if (totals.tax.state === "computed") {
      addRow(summary, totals.tax.label, totals.tax.amount, "");
    } else if (totals.tax.state === "not-computed") {
      addRow(summary, totals.tax.label + " — NOT VERIFIED, not included below", "—", "");
    }
    addRow(summary, "Total", totals.grandTotal, "grand");
    if (totals.perPax) { addRow(summary, "Per guest", totals.perPax, "muted"); }
    addRow(summary, totals.reconcileNote, "", "muted");
    if (totals.perPaxNote) { addRow(summary, totals.perPaxNote, "", "muted"); }
    addRow(summary, totals.roundingRule, "", "muted");

    var tax = totals.tax;
    var taxbox = el("div", "taxbox" + (tax.state === "not-computed" ? " unverified" : ""));
    taxbox.appendChild(el("h4", null, tax.label));
    taxbox.appendChild(el("p", "inst", tax.instrument));
    if (tax.baseNote) { taxbox.appendChild(el("p", null, tax.baseNote)); }
    taxbox.appendChild(el("p", null, tax.derivation));
    if (tax.parameters && tax.state === "computed") {
      taxbox.appendChild(el("p", null, "Figures used: " + tax.parameters + "."));
    }
    if (tax.source) { taxbox.appendChild(el("p", null, "Source: " + tax.source)); }
    if (tax.confirmation) { taxbox.appendChild(el("p", null, tax.confirmation + ".")); }
    $("taxbox").appendChild(taxbox);

    if ((doc.terms || []).length > 0) {
      var terms = $("terms");
      terms.appendChild(el("h2", "section", "Terms and conditions"));
      var ordered = document.createElement("ol");
      doc.terms.forEach(function (term) { ordered.appendChild(el("li", null, term)); });
      terms.appendChild(ordered);
    }

    var foot = [];
    if (operator.name) { foot.push("Prepared by " + operator.name + "."); }
    foot.push("This quote is an offer of a price on the terms set out in it; it is not an invoice or a receipt.");
    if (doc.stamp) {
      foot.push("It is marked " + doc.stamp + ": the statutory tax line on it has not been verified against the instrument and is not included in the total.");
    }
    foot.push("Built with the Open MSME itinerary-to-quote builder.");
    $("quotefoot").textContent = foot.join(" ");

    $("sheet").hidden = false;
  }

  function group(title, items, className) {
    var box = el("div", "group" + (className ? " " + className : ""));
    if (!items || items.length === 0) {
      box.hidden = true;
      return box;
    }
    box.appendChild(el("h4", null, title));
    var list = document.createElement("ul");
    items.forEach(function (item) {
      var row = document.createElement("li");
      row.appendChild(el("span", "lbl", item.label));
      if (item.priced) { row.appendChild(el("span", "amt", item.amount)); }
      if (item.detail) { row.appendChild(el("span", "det", item.detail)); }
      if (item.derivation) { row.appendChild(el("span", "der", item.derivation)); }
      list.appendChild(row);
    });
    box.appendChild(list);
    return box;
  }

  function addRow(table, label, amount, className) {
    var row = document.createElement("tr");
    if (className) { row.className = className; }
    var cell = el("td", null, label);
    row.appendChild(cell);
    if (amount === "") {
      cell.colSpan = 2;
    } else {
      row.appendChild(el("td", "num", amount));
    }
    table.appendChild(row);
  }

  $("print-now").addEventListener("click", function () { window.print(); });

  var id = quoteID();
  if (!id) {
    fail("No quote was named in the address. Open the print view from the builder.");
    return;
  }
  fetch("/api/document?quote=" + encodeURIComponent(id), { headers: { "Accept": "application/json" } })
    .then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (payload) {
        if (!response.ok) { throw new Error(payload.error || ("status " + response.status)); }
        return payload;
      });
    })
    .then(render)
    .catch(function (err) { fail("Could not load the quote: " + err.message); });
})();
