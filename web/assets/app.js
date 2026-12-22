/* Micro Payroll — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of a rate, a ceiling or a slab to drift out of step with the one that is
 * tested. The only arithmetic here is turning paise into rupees for the eye
 * and back again for the wire, which it does in integers.
 *
 * Everything is built with createElement and textContent rather than
 * innerHTML: a name, a note or a professional tax schedule label is whatever
 * somebody typed, and it goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node && node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- money and rates, in integers ---------- */

  // money renders paise as rupees, grouped the Indian way.
  function money(paise) {
    var value = Math.abs(Math.trunc(paise || 0));
    var whole = String(Math.floor(value / 100));
    var frac = String(value % 100);
    if (frac.length < 2) frac = "0" + frac;
    var grouped = whole;
    if (whole.length > 3) {
      var head = whole.slice(0, whole.length - 3);
      var tail = whole.slice(whole.length - 3);
      var parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      if (head) parts.unshift(head);
      grouped = parts.join(",") + "," + tail;
    }
    return ((paise || 0) < 0 ? "-" : "") + grouped + "." + frac;
  }

  function rupees(paise) { return "₹" + money(paise); }

  // toPaise parses what somebody typed into whole paise. It throws rather than
  // guessing, because a misread amount is a wrong payslip and not a visible
  // error.
  function toPaise(raw) {
    var text = String(raw === undefined || raw === null ? "" : raw).trim()
      .replace(/,/g, "").replace(/₹/g, "").replace(/^Rs\.?/i, "").trim();
    if (text === "") return 0;
    var negative = false;
    if (text[0] === "-") { negative = true; text = text.slice(1); }
    else if (text[0] === "+") { text = text.slice(1); }
    var match = /^([0-9]*)(?:\.([0-9]{0,2}))?$/.exec(text);
    if (!match) throw new Error("“" + raw + "” is not an amount in rupees");
    var whole = match[1] === "" ? 0 : parseInt(match[1], 10);
    var fracText = match[2] === undefined ? "" : match[2];
    while (fracText.length < 2) fracText += "0";
    var total = whole * 100 + parseInt(fracText, 10);
    return negative ? -total : total;
  }

  // Rates are in basis points — hundredths of a per cent — on the wire.
  function percent(bp) {
    var value = Math.abs(Math.trunc(bp || 0));
    var whole = Math.floor(value / 100), frac = value % 100;
    var text = String(whole);
    if (frac % 10 === 0 && frac !== 0) text += "." + (frac / 10);
    else if (frac !== 0) text += "." + (frac < 10 ? "0" + frac : frac);
    return ((bp || 0) < 0 ? "-" : "") + text;
  }

  function toBasisPoints(raw) { return toPaise(String(raw).replace(/%/g, "")); }

  function num(value) { var cell = el("td", "num", value); return cell; }

  /* ---------- state the page keeps ---------- */

  var state = null;     // the last /api/state payload
  var run = null;       // the last run response

  function currentMonth() { return byId("month").value; }

  function posted() { return !!(run && run.posted); }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the month ---------- */

  function loadRun() {
    var month = currentMonth();
    return api("GET", "/api/run" + (month ? "?month=" + encodeURIComponent(month) : ""))
      .then(function (payload) { run = payload; drawRun(); })
      .catch(fail);
  }

  function collectInputs() {
    var rows = Array.prototype.slice.call(document.querySelectorAll("[data-input-row]"));
    return rows.map(function (row) {
      var get = function (field) {
        var input = row.querySelector('[data-field="' + field + '"]');
        return input ? input.value : "";
      };
      var days = parseInt(get("lopDays"), 10);
      return {
        code: row.getAttribute("data-input-row"),
        lopDays: isNaN(days) ? 0 : days,
        bonus: toPaise(get("bonus")),
        arrears: toPaise(get("arrears")),
        overtime: toPaise(get("overtime")),
        pfEligibleExtras: toPaise(get("pfEligibleExtras")),
        reimbursements: toPaise(get("reimbursements")),
        otherDeductions: toPaise(get("otherDeductions")),
        note: ""
      };
    });
  }

  function saveInputs() {
    var month = currentMonth();
    if (!month) { flash("Choose a payroll month first.", "bad"); return Promise.resolve(); }
    var body;
    try { body = { month: month, inputs: collectInputs() }; }
    catch (err) { fail(err); return Promise.resolve(); }
    return api("PUT", "/api/inputs", body).then(function (payload) {
      run = payload;
      drawRun();
      flash("Saved. The figures below are worked out from them.", "ok");
    }).catch(fail);
  }

  function drawRun() {
    if (!run) return;
    byId("month-status").textContent = run.posted
      ? "Posted on " + run.postedOn + ". Frozen — the payslips below are the ones that were issued."
      : "Not posted. " + run.monthDays + " days in " + run.monthLabel + " · "
        + run.law.yearName + " " + run.financialYear + " · " + run.quarter + " · "
        + "contribution period " + run.esiPeriod;
    byId("remit-month").textContent = run.monthLabel || "";

    drawOldRules();
    drawTotals();
    drawWarnings();
    drawInputs();
    drawPayslips();
    drawChallan();
    drawECR();

    byId("post-month").disabled = run.posted || (run.lines || []).length === 0;
    byId("unpost-month").disabled = !run.posted;
    byId("save-inputs").disabled = run.posted;

    var month = currentMonth();
    byId("download-ecr").href = "/api/ecr?month=" + encodeURIComponent(month);
    byId("download-csv").href = "/api/payroll.csv?month=" + encodeURIComponent(month);
  }

  // drawOldRules marks a posted month's payslips and remittances when their figures
  // come from rules that had been replaced by then.
  function drawOldRules() {
    var post = ((state && state.outdatedPosts) || []).filter(function (item) { return item.month === run.month; })[0];
    Array.prototype.forEach.call(document.querySelectorAll("[data-old-rules]"), function (note) {
      note.hidden = !(run.posted && post);
      note.textContent = note.hidden ? "" : "Posted on rules that had already been replaced, for " + post.codes.join(", ")
        + ". These are the figures as you posted them, not what the law asks for now. Run the month has the details.";
    });
  }

  // On a phone the wide tables stack each row, and every cell shows its column's name.
  function labelCells(id) {
    var heads = byId(id).querySelectorAll("thead th");
    Array.prototype.forEach.call(byId(id).querySelectorAll("tbody tr"), function (tr) {
      Array.prototype.forEach.call(tr.children, function (cell, i) {
        cell.setAttribute("data-label", heads[i] ? heads[i].textContent : "");
      });
    });
  }

  function drawTotals() {
    var box = byId("totals");
    clear(box);
    var t = run.totals || {};
    [
      { label: "On the payroll", value: String(t.headcount || 0), plain: true },
      { label: "Gross pay", value: rupees(t.grossEarned), lead: true },
      { label: "Net to pay", value: rupees(t.netPay), lead: true },
      { label: "Provident fund", value: rupees((t.epfEmployee || 0) + (t.epfVoluntary || 0) + (t.epfEmployerPF || 0) + (t.epfEmployerEPS || 0) + (t.edli || 0) + (t.adminCharges || 0) + (t.edliAdminCharges || 0)) },
      { label: "State insurance", value: rupees((t.esiEmployee || 0) + (t.esiEmployer || 0)) },
      { label: "Professional tax", value: rupees(t.pt) },
      { label: "Tax at source", value: rupees(t.tds) },
      { label: "Cost to employer", value: rupees(t.costToEmployer), cost: true }
    ].forEach(function (item) {
      var card = el("div", "c" + (item.lead ? " lead" : "") + (item.cost ? " cost" : ""));
      card.appendChild(el("div", "n", item.value));
      card.appendChild(el("div", "l", item.label));
      box.appendChild(card);
    });
  }

  function drawWarnings() {
    var box = byId("run-warnings");
    clear(box);
    var warnings = (run.warnings || []);
    if (run.adminNote) warnings = warnings.concat([run.adminNote]);
    if (!warnings.length) return;
    var list = el("ul", "warnlist");
    warnings.forEach(function (text) { list.appendChild(el("li", null, text)); });
    box.appendChild(list);
  }

  function drawInputs() {
    var body = byId("inputs-table").querySelector("tbody");
    clear(body);
    var saved = {};
    (run.inputs || []).forEach(function (input) { saved[input.code] = input; });

    var rows = [];
    (run.lines || []).forEach(function (line) {
      rows.push({ code: line.code, name: line.name, reason: "" });
    });
    (run.skipped || []).forEach(function (skip) {
      rows.push({ code: skip.code, name: skip.name, reason: skip.reason });
    });
    rows.sort(function (a, b) { return a.code < b.code ? -1 : a.code > b.code ? 1 : 0; });

    byId("inputs-empty").hidden = rows.length > 0;
    rows.forEach(function (row) {
      var input = saved[row.code] || {};
      var tr = el("tr");
      tr.setAttribute("data-input-row", row.code);
      var who = el("td", "who", row.name || row.code);
      who.appendChild(el("small", null, row.reason ? row.code + " · " + row.reason : row.code));
      tr.appendChild(who);
      [
        { field: "lopDays", value: input.lopDays ? String(input.lopDays) : "", numeric: true },
        { field: "bonus", value: input.bonus ? money(input.bonus) : "" },
        { field: "arrears", value: input.arrears ? money(input.arrears) : "" },
        { field: "overtime", value: input.overtime ? money(input.overtime) : "" },
        { field: "pfEligibleExtras", value: input.pfEligibleExtras ? money(input.pfEligibleExtras) : "" },
        { field: "reimbursements", value: input.reimbursements ? money(input.reimbursements) : "" },
        { field: "otherDeductions", value: input.otherDeductions ? money(input.otherDeductions) : "" }
      ].forEach(function (spec) {
        var cell = el("td", "num");
        var field = el("input");
        field.type = "text";
        field.inputMode = spec.numeric ? "numeric" : "decimal";
        field.value = spec.value;
        field.disabled = posted();
        field.setAttribute("data-field", spec.field);
        field.setAttribute("aria-label", spec.field + " for " + (row.name || row.code));
        cell.appendChild(field);
        tr.appendChild(cell);
      });
      body.appendChild(tr);
    });
    labelCells("inputs-table");
  }

  /* ---------- payslips ---------- */

  function amountTable(rows, totalLabel, totalValue) {
    var table = el("table", "breakdown");
    var tbody = el("tbody");
    rows.forEach(function (row) {
      var tr = el("tr");
      tr.appendChild(el("td", null, row.label));
      tr.appendChild(num(rupees(row.amount)));
      tbody.appendChild(tr);
    });
    if (totalLabel) {
      var total = el("tr", "total");
      total.appendChild(el("td", null, totalLabel));
      total.appendChild(num(rupees(totalValue)));
      tbody.appendChild(total);
    }
    table.appendChild(tbody);
    return table;
  }

  function deductionRows(line) {
    var rows = [];
    if (line.epf.employeeShare) rows.push({ label: "Provident fund — employee", amount: line.epf.employeeShare });
    if (line.epf.voluntaryShare) rows.push({ label: "Voluntary provident fund", amount: line.epf.voluntaryShare });
    if (line.esi.employeeShare) rows.push({ label: "State insurance — employee", amount: line.esi.employeeShare });
    if (line.pt.amount) rows.push({ label: "Professional tax", amount: line.pt.amount });
    if (line.tax.thisMonth) rows.push({ label: "Tax at source, section " + run.law.salaryTDS, amount: line.tax.thisMonth });
    if (line.otherDeductions) rows.push({ label: "Other deductions", amount: line.otherDeductions });
    return rows;
  }

  function employerRows(line) {
    var rows = [];
    if (line.epf.employerPF) rows.push({ label: "Provident fund — employer", amount: line.epf.employerPF });
    if (line.epf.employerPension) rows.push({ label: "Pension scheme — employer", amount: line.epf.employerPension });
    if (line.epf.edli) rows.push({ label: "Deposit linked insurance", amount: line.epf.edli });
    if (line.esi.employerShare) rows.push({ label: "State insurance — employer", amount: line.esi.employerShare });
    return rows;
  }

  function workingDetails(line) {
    var box = el("div");

    if ((line.wageNotes || []).length) {
      var wages = el("details");
      wages.appendChild(el("summary", null, "Wages for provident fund and state insurance"));
      appendNotes(wages, line.wageNotes);
      box.appendChild(wages);
    }

    var epf = el("details");
    epf.appendChild(el("summary", null, "Provident fund, pension and insurance"));
    if (line.epf.applicable) {
      epf.appendChild(el("p", null,
        "Computed on " + rupees(line.epf.pfWages) + " of fund wages"
        + (line.epf.ceilingApplied ? " — the wage was capped at the ceiling" : "")
        + ". Pension wage " + rupees(line.epf.epsWages) + ", insurance wage " + rupees(line.epf.edliWages) + "."));
    } else {
      epf.appendChild(el("p", "reason", line.epf.reason));
    }
    appendNotes(epf, line.epf.notes);
    box.appendChild(epf);

    var esi = el("details");
    esi.appendChild(el("summary", null, "State insurance"));
    esi.appendChild(el("p", null, line.esi.covered
      ? "Covered in the contribution period " + line.esi.periodLabel + ", on wages of "
        + rupees(line.esi.wages) + ". The limit decides who is covered; it does not cap the contribution."
      : "Not covered — " + line.esi.reason + "."));
    appendNotes(esi, line.esi.notes);
    box.appendChild(esi);

    var pt = el("details");
    pt.appendChild(el("summary", null, "Professional tax"));
    if (line.pt.applicable) {
      pt.appendChild(el("p", null, "Band " + line.pt.bandIndex + " of "
        + (line.pt.scheduleLabel || line.pt.scheduleKey) + ", on wages of " + rupees(line.pt.wages)
        + ". " + rupees(line.pt.paidSoFar) + " has been deducted earlier in the year."));
      if (line.pt.scheduleSource) pt.appendChild(el("p", "src", line.pt.scheduleSource));
    } else {
      pt.appendChild(el("p", "reason", line.pt.reason));
    }
    appendNotes(pt, line.pt.notes);
    box.appendChild(pt);

    box.appendChild(taxDetails(line.tax));
    return box;
  }

  function taxDetails(tax) {
    var node = el("details");
    node.appendChild(el("summary", null, "Tax at source — the working, section " + run.law.salaryTDS));
    if (!tax.computed) {
      node.appendChild(el("p", "reason", tax.reason));
      return node;
    }
    node.appendChild(el("p", null,
      tax.regimeLabel + ". For " + run.law.yearName + " " + tax.financialYear
      + (tax.assessmentYear && run.law.yearName !== "tax year" ? ", assessment year " + tax.assessmentYear : "")
      + ", " + tax.monthsRemaining
      + " month" + (tax.monthsRemaining === 1 ? "" : "s") + " of it left including this one."));
    if (tax.regimeSource) node.appendChild(el("p", "src", tax.regimeSource));

    var rows = [
      { label: "Salary already paid this year", amount: tax.salaryPaidSoFar },
      { label: "This month", amount: tax.salaryThisMonth },
      { label: "Projected for the rest of the year", amount: tax.salaryProjected }
    ];
    if (tax.previousEmployerSalary) rows.push({ label: "Previous employer, section " + run.law.previousEmployer, amount: tax.previousEmployerSalary });
    rows.push({ label: "Standard deduction, section " + run.law.standardDeduction, amount: -tax.standardDeduction });
    if (tax.professionalTax) rows.push({ label: "Professional tax, section " + run.law.professionalTax, amount: -tax.professionalTax });
    if (tax.otherIncome) rows.push({ label: "Other income declared", amount: tax.otherIncome });
    if (tax.housePropertySetOff) rows.push({ label: "Loss from house property set off", amount: -tax.housePropertySetOff });
    (tax.chapterVIADetail || []).forEach(function (item) {
      rows.push({ label: item.label, amount: -item.amount });
    });
    node.appendChild(amountTable(rows, "Total income", tax.totalIncome));

    var slabRows = (tax.slabs || []).filter(function (slab) { return slab.income > 0; })
      .map(function (slab) {
        return {
          label: (slab.upTo ? "up to " + rupees(slab.upTo) : "above " + rupees(slab.from))
            + " at " + percent(slab.rateBP) + "% — " + rupees(slab.income),
          amount: slab.tax
        };
      });
    var taxRows = slabRows.slice();
    if (tax.rebate) taxRows.push({ label: "Rebate, section " + tax.rebateSection, amount: -tax.rebate });
    if (tax.surcharge) taxRows.push({ label: "Surcharge", amount: tax.surcharge });
    if (tax.marginalRelief) taxRows.push({ label: "Marginal relief", amount: -tax.marginalRelief });
    if (tax.cess) taxRows.push({ label: tax.cessLabel, amount: tax.cess });
    node.appendChild(amountTable(taxRows, "The year's tax", tax.totalTax));

    var spreadRows = [{ label: "Already deducted this year", amount: tax.deductedSoFar }];
    if (tax.previousEmployerTDS) spreadRows.push({ label: "Deducted by the previous employer", amount: tax.previousEmployerTDS });
    spreadRows.push({ label: "Left to deduct", amount: tax.stillToDeduct });
    node.appendChild(amountTable(spreadRows, "This month, over " + tax.monthsRemaining + " month"
      + (tax.monthsRemaining === 1 ? "" : "s"), tax.thisMonth));

    appendNotes(node, tax.notes);
    return node;
  }

  function appendNotes(parent, notes) {
    if (!notes || !notes.length) return;
    var list = el("ul", "notes");
    notes.forEach(function (text) { list.appendChild(el("li", null, text)); });
    parent.appendChild(list);
  }

  function drawPayslips() {
    var box = byId("payslips");
    clear(box);
    var lines = run.lines || [];
    byId("payslips-empty").hidden = lines.length > 0;

    lines.forEach(function (line) {
      var slip = el("div", "slip");
      var header = el("header");
      var title = el("div");
      title.appendChild(el("h3", null, line.name + " · " + run.monthLabel));
      var ids = [line.code];
      if (line.pan) ids.push("PAN " + line.pan);
      if (line.uan) ids.push("UAN " + line.uan);
      if (line.esicNumber) ids.push("ESIC " + line.esicNumber);
      title.appendChild(el("div", "ids", ids.join(" · ")));
      title.appendChild(el("div", "ids", "Paid for " + line.paidDays + " of " + line.monthDays
        + " days" + (line.lopDays ? ", " + line.lopDays + " of loss of pay" : "")));
      header.appendChild(title);
      var net = el("div", "net");
      net.appendChild(el("div", "n", rupees(line.netPay)));
      net.appendChild(el("div", "l", "net pay"));
      header.appendChild(net);
      slip.appendChild(header);

      var cols = el("div", "slipcols");
      var left = el("div");
      left.appendChild(el("h4", "sub", "Earnings"));
      var earnings = (line.earnings || []).slice();
      if (line.reimbursements) earnings.push({ label: "Reimbursements (not wages)", amount: line.reimbursements });
      left.appendChild(amountTable(earnings, "Gross pay", line.grossEarned + line.reimbursements));
      cols.appendChild(left);

      var right = el("div");
      right.appendChild(el("h4", "sub", "Deductions"));
      right.appendChild(amountTable(deductionRows(line), "Total deductions", line.totalDeductions));
      var employer = employerRows(line);
      if (employer.length) {
        right.appendChild(el("h4", "sub", "The employer also pays"));
        right.appendChild(amountTable(employer, "On top of the salary", line.employerStatutoryCost));
      }
      cols.appendChild(right);
      slip.appendChild(cols);

      if ((line.warnings || []).length) {
        var list = el("ul", "warnlist");
        line.warnings.forEach(function (text) { list.appendChild(el("li", null, text)); });
        slip.appendChild(list);
      }
      slip.appendChild(workingDetails(line));
      box.appendChild(slip);
    });

    var skippedBox = byId("skipped");
    clear(skippedBox);
    if ((run.skipped || []).length) {
      skippedBox.appendChild(el("h3", "sub", "Not paid this month"));
      var table = el("table", "breakdown");
      var tbody = el("tbody");
      run.skipped.forEach(function (skip) {
        var tr = el("tr");
        tr.appendChild(el("td", "who", skip.name || skip.code));
        tr.appendChild(el("td", null, skip.reason));
        tbody.appendChild(tr);
      });
      table.appendChild(tbody);
      skippedBox.appendChild(table);
    }
  }

  /* ---------- remittances ---------- */

  function drawChallan() {
    var box = byId("challan");
    clear(box);
    var challan = run.challan || {};
    [
      { title: "To the Employees' Provident Fund Organisation", lines: challan.epf, total: challan.epfTotal },
      { title: "To the Employees' State Insurance Corporation", lines: challan.esi, total: challan.esiTotal },
      { title: "To the state, professional tax", lines: challan.pt, total: challan.ptTotal },
      { title: "To the Income-tax Department", lines: challan.tds, total: challan.tdsTotal }
    ].forEach(function (group) {
      if (!group.lines || !group.lines.length) return;
      box.appendChild(el("h3", "sub", group.title));
      var table = el("table", "breakdown");
      var tbody = el("tbody");
      group.lines.forEach(function (line) {
        var tr = el("tr");
        var label = el("td", null, line.label);
        if (line.note) label.appendChild(el("small", null, line.note));
        tr.appendChild(label);
        tr.appendChild(num(rupees(line.amount)));
        tbody.appendChild(tr);
      });
      var total = el("tr", "total");
      total.appendChild(el("td", null, "Total"));
      total.appendChild(num(rupees(group.total)));
      tbody.appendChild(total);
      table.appendChild(tbody);
      box.appendChild(table);
    });
    if (!box.firstChild) box.appendChild(el("p", "empty", "Nothing to remit for this month."));
    appendNotes(box, challan.notes);
  }

  function drawECR() {
    var head = byId("ecr-head");
    clear(head);
    (state && state.ecrHeader ? state.ecrHeader : []).forEach(function (name) {
      head.appendChild(el("th", null, name));
    });
    var body = byId("ecr-table").querySelector("tbody");
    clear(body);
    var rows = run.ecr || [];
    byId("ecr-empty").hidden = rows.length > 0;
    rows.forEach(function (row) {
      var tr = el("tr");
      row.forEach(function (cell) { tr.appendChild(el("td", null, cell)); });
      body.appendChild(tr);
    });
    labelCells("ecr-table");
  }

  /* ---------- staff ---------- */

  function fillSelect(select, keys, blankLabel) {
    clear(select);
    if (blankLabel !== undefined) {
      var blank = el("option", null, blankLabel);
      blank.value = "";
      select.appendChild(blank);
    }
    keys.forEach(function (key) {
      var option = el("option", null, key);
      option.value = key;
      select.appendChild(option);
    });
  }

  function drawStaff() {
    var body = byId("staff-table").querySelector("tbody");
    clear(body);
    var employees = (state && state.employees) || [];
    byId("staff-empty").hidden = employees.length > 0;

    employees.forEach(function (employee) {
      var pay = employee.pay || {};
      var gross = (pay.basic || 0) + (pay.dearnessAllowance || 0) + (pay.retainingAllowance || 0)
        + (pay.houseRentAllowance || 0) + (pay.otherAllowances || 0);
      var tr = el("tr");
      tr.appendChild(el("td", "mono", employee.code));
      var who = el("td", "who", employee.name);
      if (employee.joinedOn) who.appendChild(el("small", null, "joined " + employee.joinedOn
        + (employee.leftOn ? ", left " + employee.leftOn : "")));
      else if (employee.leftOn) who.appendChild(el("small", null, "left " + employee.leftOn));
      tr.appendChild(who);
      tr.appendChild(num(rupees(gross)));
      tr.appendChild(num(rupees((state.wages || {})[employee.code])));
      tr.appendChild(el("td", "mono", employee.pan || "—"));
      tr.appendChild(el("td", "mono", employee.uan || "—"));
      tr.appendChild(el("td", null, employee.epfMember ? (employee.epsMember ? "fund + pension" : "fund only") : "outside"));
      tr.appendChild(el("td", null, (employee.declarations && employee.declarations.regime) || "default"));

      var actions = el("td");
      var edit = el("button", "linkbtn", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadEmployeeIntoForm(employee); });
      actions.appendChild(edit);
      var remove = el("button", "linkbtn danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/employee?code=" + encodeURIComponent(employee.code))
          .then(function () { flash(employee.code + " taken off the register.", "ok"); return refresh(); })
          .catch(fail);
      });
      actions.appendChild(remove);
      tr.appendChild(actions);
      body.appendChild(tr);
    });
    labelCells("staff-table");
  }

  var payFields = {
    "e-basic": "basic", "e-da": "dearnessAllowance", "e-retaining": "retainingAllowance",
    "e-hra": "houseRentAllowance", "e-other": "otherAllowances"
  };
  var declFields = {
    "e-80c": "section80C", "e-80ccd": "section80CCD1B", "e-80d": "section80D",
    "e-othervia": "otherChapterVIA", "e-hp": "housePropertyLoss", "e-otherinc": "otherIncome",
    "e-prevsal": "previousEmployerSalary", "e-prevtds": "previousEmployerTDS",
    "e-nps": "employerNPSMonthly"
  };

  function loadEmployeeIntoForm(employee) {
    byId("staff-form-title").textContent = "Edit " + employee.code;
    byId("e-code").value = employee.code;
    byId("e-name").value = employee.name || "";
    byId("e-pan").value = employee.pan || "";
    byId("e-uan").value = employee.uan || "";
    byId("e-esic").value = employee.esicNumber || "";
    byId("e-joined").value = employee.joinedOn || "";
    byId("e-left").value = employee.leftOn || "";
    byId("e-regime").value = (employee.declarations && employee.declarations.regime) || "";
    byId("e-pt").value = employee.ptScheduleKey || "";
    byId("e-epffrom").value = employee.epfFrom || "";
    byId("e-epsfrom").value = employee.epsFrom || "";
    var asWages = (employee.pay || {}).otherAllowancesAsWages;
    byId("e-otherwages").value = asWages === undefined || asWages === null ? "" : money(asWages);
    byId("e-vpf").value = employee.voluntaryPFRateBP ? percent(employee.voluntaryPFRateBP) : "";
    byId("e-note").value = employee.note || "";
    Object.keys(payFields).forEach(function (id) {
      var value = (employee.pay || {})[payFields[id]] || 0;
      byId(id).value = value ? money(value) : "";
    });
    Object.keys(declFields).forEach(function (id) {
      var value = (employee.declarations || {})[declFields[id]] || 0;
      byId(id).value = value ? money(value) : "";
    });
    byId("e-epf").checked = !!employee.epfMember;
    byId("e-eps").checked = !!employee.epsMember;
    byId("e-full").checked = !!employee.contributeOnFullWage;
    byId("e-disability").checked = !!employee.hasDisability;
    byId("e-noesi").checked = !!employee.excludeFromESI;
    byId("e-nopt").checked = !!employee.excludeFromPT;
    show("staff");
    byId("e-name").focus();
  }

  function clearEmployeeForm() {
    byId("staff-form-title").textContent = "Add an employee";
    ["e-code", "e-name", "e-pan", "e-uan", "e-esic", "e-joined", "e-left", "e-vpf", "e-note",
      "e-epffrom", "e-epsfrom", "e-otherwages"]
      .forEach(function (id) { byId(id).value = ""; });
    Object.keys(payFields).forEach(function (id) { byId(id).value = ""; });
    Object.keys(declFields).forEach(function (id) { byId(id).value = ""; });
    byId("e-regime").value = "";
    byId("e-pt").value = "";
    byId("e-epf").checked = true;
    byId("e-eps").checked = true;
    ["e-full", "e-disability", "e-noesi", "e-nopt"].forEach(function (id) { byId(id).checked = false; });
  }

  function saveEmployee() {
    var employee;
    try {
      employee = {
        code: byId("e-code").value,
        name: byId("e-name").value,
        pan: byId("e-pan").value,
        uan: byId("e-uan").value,
        esicNumber: byId("e-esic").value,
        joinedOn: byId("e-joined").value,
        leftOn: byId("e-left").value,
        pay: {},
        epfMember: byId("e-epf").checked,
        epsMember: byId("e-eps").checked,
        epfFrom: byId("e-epffrom").value,
        epsFrom: byId("e-epsfrom").value,
        contributeOnFullWage: byId("e-full").checked,
        voluntaryPFRateBP: toBasisPoints(byId("e-vpf").value),
        hasDisability: byId("e-disability").checked,
        excludeFromESI: byId("e-noesi").checked,
        ptScheduleKey: byId("e-pt").value,
        excludeFromPT: byId("e-nopt").checked,
        declarations: { regime: byId("e-regime").value },
        note: byId("e-note").value
      };
      Object.keys(payFields).forEach(function (id) {
        employee.pay[payFields[id]] = toPaise(byId(id).value);
      });
      // Left blank, nobody has said; the tool asks. Nought is an answer.
      if (byId("e-otherwages").value.trim() !== "") {
        employee.pay.otherAllowancesAsWages = toPaise(byId("e-otherwages").value);
      }
      Object.keys(declFields).forEach(function (id) {
        employee.declarations[declFields[id]] = toPaise(byId(id).value);
      });
    } catch (err) { fail(err); return; }

    api("PUT", "/api/employee", employee).then(function (saved) {
      flash(saved.code + " saved.", "ok");
      clearEmployeeForm();
      return refresh();
    }).catch(fail);
  }

  /* ---------- rates ---------- */

  // drawOutdated shows what the saved rate file has from before the law changed.
  function drawOutdated() {
    var list = byId("outdated-list");
    clear(list);
    (state.outdated || []).forEach(function (item) {
      var row = el("li");
      row.appendChild(el("strong", null, item.what + ". "));
      row.appendChild(document.createTextNode("Your file: " + item.saved + ". Now: " + item.now
        + ". Out of date since " + item.since + ". Source: " + item.source + "."));
      list.appendChild(row);
    });
    byId("outdated").hidden = !(state.outdated || []).length;

    var posts = state.outdatedPosts || [];
    byId("posted-old").hidden = !posts.length;
    byId("posted-old").textContent = posts.length ? "Posted on figures the law had already replaced: "
      + posts.map(function (post) { return post.month + " (" + post.codes.join(", ") + ")"; }).join("; ")
      + ". They stay as they were posted. Provident fund may have been underpaid and state insurance overpaid "
      + "or left out: ask your provident fund and ESIC offices how to put it right before you unpost anything." : "";
  }

  // The ceilings that came in later, each set with the day it began.
  function drawLaterCeilings(epf) {
    var box = byId("later-ceilings");
    clear(box);
    var sets = epf.ceilingsFrom || [];
    Array.prototype.forEach.call(document.querySelectorAll("[data-ceiling-until]"), function (hint) {
      hint.textContent = sets.length ? "before " + sets[0].from : "every month";
    });
    sets.forEach(function (set, i) {
      var row = el("div", "row3");
      ceilingFields.forEach(function (spec) {
        var field = el("div", "field");
        var label = el("label", null, spec.label + " ");
        label.htmlFor = "c-later-" + i + "-" + spec.key;
        label.appendChild(el("span", "hint", "from " + set.from));
        var wrap = el("div", "inp has-pre");
        wrap.appendChild(el("span", "pre", "₹"));
        var input = el("input");
        input.type = "text";
        input.inputMode = "decimal";
        input.id = label.htmlFor;
        input.value = money(set[spec.key]);
        wrap.appendChild(input);
        field.appendChild(label);
        field.appendChild(wrap);
        row.appendChild(field);
      });
      box.appendChild(row);
      if (set.source) box.appendChild(el("p", "src", set.source));
    });
  }

  var ceilingFields = [
    { key: "wageCeiling", label: "Wage ceiling" },
    { key: "pensionWageCeiling", label: "Pension wage ceiling" },
    { key: "edliWageCeiling", label: "Insurance wage ceiling" }
  ];

  function drawRates() {
    var cfg = state.config;
    byId("config-path").textContent = state.configFile;
    byId("epf-source").textContent = cfg.epf.source + " — " + cfg.epf.verify;
    byId("esi-source").textContent = cfg.esi.source + " — " + cfg.esi.verify;
    byId("pt-source").textContent = cfg.professionalTax.source + " — " + cfg.professionalTax.verify;
    byId("tds-source").textContent = cfg.tds.source + " — " + cfg.tds.verify;

    byId("c-epf-ee").value = percent(cfg.epf.employeeRateBP);
    byId("c-epf-er").value = percent(cfg.epf.employerRateBP);
    byId("c-epf-eps").value = percent(cfg.epf.pensionRateBP);
    byId("c-epf-ceiling").value = money(cfg.epf.wageCeiling);
    byId("c-epf-pceiling").value = money(cfg.epf.pensionWageCeiling);
    byId("c-epf-iceiling").value = money(cfg.epf.edliWageCeiling);
    drawLaterCeilings(cfg.epf);
    var noMember = cfg.epf.adminChargesNoMembers;
    byId("c-epf-nomember").value = noMember === undefined || noMember === null ? "" : money(noMember);
    byId("c-epf-edli").value = percent(cfg.epf.edliRateBP);
    byId("c-epf-admin").value = percent(cfg.epf.adminChargesRateBP);
    byId("c-epf-adminmin").value = money(cfg.epf.adminChargesMinimum);

    byId("c-esi-ee").value = percent(cfg.esi.employeeRateBP);
    byId("c-esi-er").value = percent(cfg.esi.employerRateBP);
    byId("c-esi-ceiling").value = money(cfg.esi.wageCeiling);
    byId("c-esi-dceiling").value = money(cfg.esi.disabilityWageCeiling);
    byId("c-esi-exempt").value = money(cfg.esi.exemptDailyWage);

    byId("c-pt-cap").value = money(cfg.professionalTax.annualCeiling);
    byId("c-tds-cess").value = percent(cfg.tds.cessRateBP);

    [["c-epf-round", cfg.epf.rounding], ["c-esi-round", cfg.esi.rounding], ["c-tds-round", cfg.tds.rounding]]
      .forEach(function (pair) {
        fillSelect(byId(pair[0]), state.roundings);
        byId(pair[0]).value = pair[1];
      });

    fillSelect(byId("c-pt-state"), state.ptScheduleKeys, "— none selected, nothing is deducted —");
    byId("c-pt-state").value = cfg.professionalTax.stateKey || "";
    fillSelect(byId("c-tds-regime"), state.regimeKeys, "— none, no tax is deducted —");
    byId("c-tds-regime").value = cfg.tds.defaultRegime || "";

    drawPTBands();
    drawRegimeDetail();
    byId("config-json").value = JSON.stringify(cfg, null, 2);
  }

  function drawPTBands() {
    var key = byId("c-pt-state").value;
    var schedule = key ? state.config.professionalTax.schedules[key] : null;
    var box = byId("pt-bands");
    clear(box);
    if (!schedule) {
      box.textContent = "No schedule selected — nothing is deducted.";
      return;
    }
    var bands = (schedule.slabs || []).map(function (slab) {
      return (slab.upTo ? "up to " + rupees(slab.upTo) : "above that") + ": " + rupees(slab.amount);
    });
    box.textContent = schedule.label + " — " + bands.join(" · ");
  }

  function drawRegimeDetail() {
    var box = byId("regime-detail");
    clear(box);
    var keys = state.regimeKeys || [];
    keys.forEach(function (key) {
      var regime = state.config.tds.regimes[key];
      var node = el("details");
      var summary = el("summary", null, key + " — " + regime.label);
      if (key === state.config.tds.defaultRegime) summary.appendChild(el("span", "verify-chip", "default"));
      node.appendChild(summary);
      node.appendChild(el("p", "src", regime.source + " — " + regime.verify));
      if (regime.note) node.appendChild(el("p", null, regime.note));
      var rows = (regime.slabs || []).map(function (slab) {
        return {
          label: slab.upTo ? "up to " + rupees(slab.upTo) : "above the slab before it",
          amount: null, rate: percent(slab.rateBP) + "%"
        };
      });
      var table = el("table", "breakdown");
      var tbody = el("tbody");
      rows.forEach(function (row) {
        var tr = el("tr");
        tr.appendChild(el("td", null, row.label));
        tr.appendChild(num(row.rate));
        tbody.appendChild(tr);
      });
      [
        ["Standard deduction", rupees(regime.standardDeduction)],
        ["Professional tax deductible", regime.allowProfessionalTax ? "yes" : "no"],
        ["Declared deductions, Chapter VI-A / VIII", regime.allowChapterVIA ? "yes" : "no"],
        ["Loss from house property set off", regime.allowHousePropertyLoss ? "yes" : "no"],
        ["Rebate, section " + regime.rebate.section + (regime.rebate.section === "87A" ? " / 156" : ""), rupees(regime.rebate.maxRebate)
          + " up to a total income of " + rupees(regime.rebate.maxTotalIncome)
          + (regime.rebate.marginalRelief ? ", with marginal relief" : "")],
        ["Surcharge bands in the file", String((regime.surcharge || []).length)]
      ].forEach(function (pair) {
        var tr = el("tr", "sub");
        tr.appendChild(el("td", null, pair[0]));
        tr.appendChild(num(pair[1]));
        tbody.appendChild(tr);
      });
      table.appendChild(tbody);
      node.appendChild(table);
      box.appendChild(node);
    });
  }

  function saveRates() {
    var cfg;
    try {
      cfg = JSON.parse(JSON.stringify(state.config));
      cfg.epf.employeeRateBP = toBasisPoints(byId("c-epf-ee").value);
      cfg.epf.employerRateBP = toBasisPoints(byId("c-epf-er").value);
      cfg.epf.pensionRateBP = toBasisPoints(byId("c-epf-eps").value);
      cfg.epf.wageCeiling = toPaise(byId("c-epf-ceiling").value);
      cfg.epf.pensionWageCeiling = toPaise(byId("c-epf-pceiling").value);
      cfg.epf.edliWageCeiling = toPaise(byId("c-epf-iceiling").value);
      (cfg.epf.ceilingsFrom || []).forEach(function (set, i) {
        ceilingFields.forEach(function (spec) {
          set[spec.key] = toPaise(byId("c-later-" + i + "-" + spec.key).value);
        });
      });
      cfg.epf.adminChargesNoMembers = byId("c-epf-nomember").value.trim() === ""
        ? null : toPaise(byId("c-epf-nomember").value);
      cfg.epf.edliRateBP = toBasisPoints(byId("c-epf-edli").value);
      cfg.epf.adminChargesRateBP = toBasisPoints(byId("c-epf-admin").value);
      cfg.epf.adminChargesMinimum = toPaise(byId("c-epf-adminmin").value);
      cfg.epf.rounding = byId("c-epf-round").value;

      cfg.esi.employeeRateBP = toBasisPoints(byId("c-esi-ee").value);
      cfg.esi.employerRateBP = toBasisPoints(byId("c-esi-er").value);
      cfg.esi.wageCeiling = toPaise(byId("c-esi-ceiling").value);
      cfg.esi.disabilityWageCeiling = toPaise(byId("c-esi-dceiling").value);
      cfg.esi.exemptDailyWage = toPaise(byId("c-esi-exempt").value);
      cfg.esi.rounding = byId("c-esi-round").value;

      cfg.professionalTax.stateKey = byId("c-pt-state").value;
      cfg.professionalTax.annualCeiling = toPaise(byId("c-pt-cap").value);

      cfg.tds.defaultRegime = byId("c-tds-regime").value;
      cfg.tds.cessRateBP = toBasisPoints(byId("c-tds-cess").value);
      cfg.tds.rounding = byId("c-tds-round").value;
    } catch (err) { fail(err); return; }

    api("PUT", "/api/config", cfg).then(function () {
      flash("Rates saved. Posted months keep the figures they were posted with.", "ok");
      return refresh();
    }).catch(fail);
  }

  function saveRatesJSON() {
    var cfg;
    try { cfg = JSON.parse(byId("config-json").value); }
    catch (err) { flash("That is not valid JSON: " + err.message, "bad"); return; }
    api("PUT", "/api/config", cfg).then(function () {
      flash("Rate file saved.", "ok");
      return refresh();
    }).catch(fail);
  }

  /* ---------- establishment and data ---------- */

  function drawEstablishment() {
    var x = state.establishment || {};
    byId("x-name").value = x.name || "";
    byId("x-address").value = x.address || "";
    byId("x-state").value = x.state || "";
    byId("x-pf").value = x.pfCode || "";
    byId("x-esic").value = x.esicCode || "";
    byId("x-tan").value = x.tan || "";
    byId("x-pan").value = x.pan || "";
    byId("path-data").textContent = state.dataFile;
    byId("path-config").textContent = state.configFile;
    byId("data-file").textContent = state.dataFile;
    byId("data-file").title = "Your payroll is stored at " + state.dataFile;
  }

  function saveEstablishment() {
    api("PUT", "/api/establishment", {
      name: byId("x-name").value,
      address: byId("x-address").value,
      state: byId("x-state").value,
      pfCode: byId("x-pf").value,
      esicCode: byId("x-esic").value,
      tan: byId("x-tan").value,
      pan: byId("x-pan").value
    }).then(function () {
      flash("The establishment details are saved.", "ok");
      return refresh();
    }).catch(fail);
  }

  function importCSV(input, mode) {
    var file = input.files && input.files[0];
    if (!file) return;
    var reader = new FileReader();
    reader.onload = function () {
      fetch("/api/employees.csv?mode=" + mode, {
        method: "POST",
        headers: { "Content-Type": "text/csv" },
        body: reader.result
      }).then(function (response) {
        return response.json().then(function (payload) {
          if (!response.ok) throw new Error(payload.error || ("the tool returned " + response.status));
          return payload;
        });
      }).then(function (payload) {
        var message = payload.employees + " employees on the register after the import.";
        if (payload.warnings.length) message += " " + payload.warnings.join(" ");
        flash(message, payload.warnings.length ? "bad" : "ok");
        return refresh();
      }).catch(fail);
    };
    reader.readAsText(file);
    input.value = "";
  }

  /* ---------- wiring ---------- */

  function refresh() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      byId("verify-words").textContent = "The standing instruction in the rate file: "
        + state.verifyNotice + ".";
      fillSelect(byId("e-regime"), state.regimeKeys, "— the rate file's default —");
      fillSelect(byId("e-pt"), state.ptScheduleKeys, "— the register's —");
      drawStaff();
      drawRates();
      drawOutdated();
      drawEstablishment();
      if (!currentMonth()) byId("month").value = state.nextMonth || state.thisMonth;
      return loadRun();
    }).catch(fail);
  }

  byId("month").addEventListener("change", loadRun);
  byId("save-inputs").addEventListener("click", saveInputs);
  byId("post-month").addEventListener("click", function () {
    var month = currentMonth();
    var body;
    try { body = { month: month, inputs: collectInputs() }; }
    catch (err) { fail(err); return; }
    api("POST", "/api/post", body).then(function (payload) {
      run = payload;
      drawRun();
      flash(run.monthLabel + " is posted and frozen.", "ok");
      return refresh();
    }).catch(fail);
  });
  byId("unpost-month").addEventListener("click", function () {
    api("POST", "/api/unpost", { month: currentMonth() }).then(function (payload) {
      var removed = (payload.removed || []).join(", ");
      flash("Unposted " + removed + ". Run them again when you are ready.", "ok");
      return refresh();
    }).catch(fail);
  });

  byId("save-employee").addEventListener("click", saveEmployee);
  byId("clear-employee").addEventListener("click", clearEmployeeForm);
  byId("save-rates").addEventListener("click", saveRates);
  byId("take-current").addEventListener("click", function () {
    api("POST", "/api/config/current").then(function () {
      flash("The current figures are in your rate file. Your other figures are as you left them.", "ok");
      return refresh();
    }).catch(fail);
  });
  byId("reload-rates").addEventListener("click", function () { refresh(); });
  byId("save-json").addEventListener("click", saveRatesJSON);
  byId("reload-json").addEventListener("click", function () { refresh(); });
  byId("c-pt-state").addEventListener("change", drawPTBands);
  byId("save-establishment").addEventListener("click", saveEstablishment);
  byId("import-merge").addEventListener("change", function () { importCSV(this, "merge"); });
  byId("import-replace").addEventListener("change", function () { importCSV(this, "replace"); });

  clearEmployeeForm();
  refresh();
})();
