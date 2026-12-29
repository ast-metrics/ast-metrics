(() => {
  const page = document.querySelector(".atlas");
  const tools = page.querySelector(".atlas-tools");
  const search = tools.querySelector("input");
  const language = tools.querySelector("select");
  const buttons = [...tools.querySelectorAll("button")];
  const cards = [...page.querySelectorAll("[data-keywords]")];
  const empty = page.querySelector(".atlas-empty");
  const params = new URLSearchParams(location.search);
  let earlier = params.get("release") === "earlier";

  function update() {
    const term = search.value.toLowerCase().trim();
    let count = 0;
    for (const card of cards) {
      card.hidden = !card.dataset.keywords.toLowerCase().includes(term) ||
        (language.value !== "" && card.dataset.language !== language.value);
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
    if (language.value) url.searchParams.set("language", language.value);
    else url.searchParams.delete("language");
    history.replaceState(null, "", url);
  }

  // Older shared URLs used a project fragment instead of a report URL.
  function openProject() {
    const card = cards.find(item => "#" + item.id === location.hash);
    if (!card) return;
    const versions = card.querySelectorAll(".open-map");
    location.replace(versions[earlier ? 0 : 1].href);
  }
  window.addEventListener("hashchange", openProject);
  openProject();

  const legend = page.querySelector(".legend");
  const help = legend.querySelector("button");
  const tip = legend.querySelector('[role="tooltip"]');
  help.setAttribute("aria-describedby", tip.id);
  let pinned = false;
  function closeTip() {
    pinned = false;
    tip.hidden = true;
  }
  legend.addEventListener("mouseenter", () => { tip.hidden = false; });
  legend.addEventListener("mouseleave", () => { if (!pinned) closeTip(); });
  help.addEventListener("focus", () => { tip.hidden = false; });
  help.addEventListener("blur", closeTip);
  help.addEventListener("click", event => {
    event.preventDefault();
    pinned = !pinned;
    tip.hidden = !pinned;
  });
  document.addEventListener("keydown", event => {
    if (event.key === "Escape") closeTip();
  });
  document.addEventListener("click", event => {
    if (!legend.contains(event.target)) closeTip();
  });

  language.value = params.get("language") || "";
  if (language.selectedIndex < 0) language.selectedIndex = 0;
  language.addEventListener("change", save);
  search.value = params.get("project") || "";
  search.addEventListener("input", save);
  empty.querySelector("button").onclick = () => {
    language.value = "";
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
