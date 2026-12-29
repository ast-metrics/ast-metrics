(() => {
  const page = document.querySelector(".atlas");
  const tools = page.querySelector(".atlas-tools");
  const search = tools.querySelector("input");
  const buttons = [...tools.querySelectorAll("button")];
  const cards = [...page.querySelectorAll("[data-keywords]")];
  const empty = page.querySelector(".atlas-empty");
  const params = new URLSearchParams(location.search);
  let earlier = params.get("release") === "earlier";

  function update() {
    const term = search.value.toLowerCase().trim();
    let count = 0;
    for (const card of cards) {
      card.hidden = !card.dataset.keywords.toLowerCase().includes(term);
      if (!card.hidden) count++;
      const [before, after] = card.querySelectorAll(".snapshot");
      before.hidden = !earlier;
      after.hidden = earlier;
    }
    tools.querySelector("output").textContent = count + (count === 1 ? " project" : " projects");
    empty.hidden = count > 0;
    buttons[0].setAttribute("aria-pressed", String(earlier));
    buttons[1].setAttribute("aria-pressed", String(!earlier));
  }

  function save() {
    update();
    // Local file previews can still filter without changing the address.
    if (location.protocol === "file:") return;
    const url = new URL(location.href);
    if (earlier) url.searchParams.set("release", "earlier");
    else url.searchParams.delete("release");
    if (search.value) url.searchParams.set("project", search.value);
    else url.searchParams.delete("project");
    if (cards.some(card => card.hidden && "#" + card.id === url.hash)) url.hash = "";
    history.replaceState(null, "", url);
  }

  search.value = params.get("project") || "";
  search.addEventListener("input", save);
  empty.querySelector("button").onclick = () => {
    search.value = "";
    save();
    search.focus();
  };
  buttons.forEach((button, index) => {
    button.onclick = () => {
      earlier = index === 0;
      save();
    };
  });
  tools.hidden = false;
  update();
})();
