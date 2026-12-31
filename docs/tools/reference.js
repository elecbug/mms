// Build read-only controls from the two local specifications. No application requests.
"use strict";
(() => {
  const ko = document.documentElement.lang === "ko";
  const text = (en, kr) => ko ? kr : en;
  const element = (tag, value) => {
    const node = document.createElement(tag);
    if (value !== undefined) node.textContent = value;
    return node;
  };
  const code = value => element("code", value);
  const title = ref => ref.split("/").at(-1);
  const pretty = value => JSON.stringify(value, null, 2);

  function row(parent, label, names) {
    if (!names?.length) return;
    const line = element("div");
    line.className = "ref-row";
    line.append(element("strong", label), ...names.map(code));
    parent.append(line);
  }

  function options(parent, label, items) {
    const field = element("label", label);
    const menu = element("select");
    items.forEach((name, i) => menu.add(new Option(name, String(i))));
    field.append(menu);
    parent.append(field);
    return menu;
  }

  function source(parent, label, value, open) {
    const block = element("details");
    block.open = open;
    block.append(element("summary", label), element("pre", value));
    parent.append(block);
    return block;
  }

  // Keep the original clauses intact. Never merge allOf, oneOf or dependentRequired.
  function definitions(parent, root, name, schemas, open) {
    const list = [[name, root]];
    const seen = new Set([name]);
    function collect(value) {
      if (!value || typeof value !== "object") return;
      if (value.$ref) {
        const key = title(value.$ref);
        if (!seen.has(key)) {
          seen.add(key);
          list.push([key, schemas[key]]);
          collect(schemas[key]);
        }
      }
      for (const item of Object.values(value)) collect(item);
    }
    collect(root);
    const label = text("Schema", "스키마");
    const box = source(parent, label+" · "+name, pretty(root), open);
    if (list.length > 1) {
      const menu = options(box, text("Definition", "정의 선택"), list.map(item => item[0]));
      const pre = box.querySelector("pre");
      box.append(pre);
      menu.addEventListener("change", () => {
        const [key, shape] = list[menu.selectedIndex];
        box.firstElementChild.textContent = label+" · "+key;
        pre.textContent = pretty(shape);
        pre.scrollTo(0, 0);
      });
    }
  }

  function choiceTitle(choice) {
    if (choice.message) {
      const group = {
        Join:text("Join", "입장"), Action:text("Client", "클라이언트"), ServerFrame:text("Server", "서버")
      };
      return group[choice.status]+" · "+choice.message+" · "+title(choice.schema.$ref);
    }
    const label = choice.status === "request" ? text("Request", "요청") : choice.status;
    return label+" · "+choice.media;
  }

  function display(parent, item, schemas) {
    parent.replaceChildren();
    const inline = text("Inline", "직접 정의");
    const name = item.schema.$ref ? title(item.schema.$ref) : inline;
    const schema = item.schema.$ref ? schemas[name] : item.schema;
    if (item.status === "request") {
      parent.append(element("strong", item.required
        ? text("Body required", "본문 필수") : text("Body optional", "본문 선택")));
    }
    if (item.media === "application/x-ndjson") {
      parent.append(element("strong", text("One schema per nonblank line", "빈 줄을 제외한 한 줄의 스키마")));
    }
    row(parent, text("Response headers", "응답 헤더"), item.headers);
    row(parent, text("Top-level required", "최상위 필수 필드"), schema.required);
    row(parent, text("Other declared fields", "나머지 선언 필드"),
        Object.keys(schema.properties || {}).filter(k => !schema.required?.includes(k)));
    const clauses = ["oneOf","anyOf","allOf","dependentRequired","if"].filter(k => k in schema);
    row(parent, text("Check these conditions in the schema", "스키마에서 확인할 조건"), clauses);
    for (const note of [item.description, schema.description]) {
      if (!note) continue;
      const description = element("p", note);
      description.lang = "en";
      parent.append(description);
    }
    const samples = Object.entries(item.examples || {});
    for (const [i, [key, sample]] of samples.entries()) {
      const label = text("Example", "예제") + (key ? " · "+key : "");
      const content = item.media === "application/json" ? pretty(sample) : sample;
      source(parent, label, content, i === 0);
    }
    definitions(parent, schema, name, schemas, !samples.length || !!clauses.length);
  }

  function controls(card, entry) {
    const panel = element("div");
    const http = !!entry.name;
    if (http) {
      row(panel, text("Access", "접근 권한"), [entry.access[ko ? 1 : 0]]);
      row(panel, text("Required request headers", "필수 요청 헤더"), entry.required);
      row(panel, text("Other request headers", "기타 요청 헤더"), entry.optional);
      row(panel, text("Required query parameters", "필수 쿼리 매개변수"), entry.requiredQuery);
      row(panel, text("Optional query parameters", "선택 쿼리 매개변수"), entry.optionalQuery);
    }
    const labels = entry.choices.map(choiceTitle);
    const output = element("div");
    output.className = "ref-view";
    let select;
    if (labels.length > 1) {
      select = options(panel, http ? text("Request or response", "요청 또는 응답") :
        text("Message", "메시지"), labels);
    } else {
      panel.append(element("strong", labels[0]));
    }
    panel.append(output);
    card.append(panel);
    const render = () => display(output, entry.choices[select?.selectedIndex ?? 0],
      http ? manualContracts.http : manualContracts.ws);
    select?.addEventListener("change", render);
    render();
  }

  for (const heading of document.querySelectorAll("main [data-contract]")) {
    const entry = manualContracts.operations[heading.dataset.contract];
    const card = element("details");
    card.className = "contract";
    const summary = element("summary");
    if (entry.name) {
      summary.append(text("Fields and examples", "필드와 예제")+" ", code(entry.name));
    } else {
      summary.append(text("Message fields", "메시지 필드")+" ", code("WebSocket"));
    }
    card.append(summary);
    card.addEventListener("toggle", () => {
      if (card.open && card.childElementCount === 1) controls(card, entry);
    });
    heading.after(card);
  }
})();
