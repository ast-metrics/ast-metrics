// Marks JS availability: entrance animations are gated behind this class so
// the landing page stays fully visible when JavaScript is unavailable.
document.documentElement.classList.add("js");

document.addEventListener("DOMContentLoaded", function () {
  // Intersection Observer for fade-up animations
  const observer = new IntersectionObserver((entries, observer) => {
    entries.forEach(entry => {
      if (entry.isIntersecting) {
        entry.target.classList.add("visible");
        observer.unobserve(entry.target);
      }
    });
  }, { root: null, rootMargin: "0px", threshold: 0.1 });

  document.querySelectorAll(".fade-up").forEach(el => observer.observe(el));

  const demo = document.querySelector(".cycle-demo");
  if (demo) {
    const button = demo.querySelector("button");
    const status = demo.querySelector("strong");
    const title = demo.querySelector("title");
    const cycle = { status: status.textContent, title: title.textContent };
    button.hidden = false;
    button.addEventListener("click", () => {
      const removed = demo.classList.toggle("without-import");
      button.textContent = removed ? "Add import" : "Remove import";
      status.textContent = removed ? "No cycle" : cycle.status;
      title.textContent = removed ? "Checkout imports orders, which imports payments." : cycle.title;
      demo.querySelector(".cycle-import").setAttribute("aria-hidden", String(removed));
    });
  }

  const card = document.querySelector("#install .lp-install-card");
  if (!card) return;

  const picker = card.querySelector(".install-choice");
  const select = picker.querySelector("select");
  const command = card.querySelector(".install-command");
  const copy = card.querySelector(".install-copy");
  const status = card.querySelector(".install-status");

  const analysis = card.querySelector(".analysis-command");
  const args = analysis.textContent.slice("ast-metrics".length);

  function update() {
    const option = select.selectedOptions[0];
    const run = option.hasAttribute("data-run");
    command.textContent = run ? option.value + args : option.value;
    analysis.closest(".analysis-step").hidden = run;
    analysis.textContent = (option.dataset.prefix || "ast-metrics") + args;
    status.textContent = "";
  }

  picker.hidden = false;
  update();
  select.addEventListener("change", update);
  if (!navigator.clipboard) return;
  const analysisCopy = copy.cloneNode(true);
  analysisCopy.setAttribute("aria-label", "Copy analysis command");
  analysis.after(analysisCopy);

  function wireCopy(button, source, feedback) {
    let reset;
    button.hidden = false;
    button.addEventListener("click", async () => {
      const text = source.textContent;
      try {
        await navigator.clipboard.writeText(text);
        if (text !== source.textContent) return;
        feedback.textContent = "Command copied.";
        clearTimeout(reset);
        reset = setTimeout(() => { feedback.textContent = ""; }, 2000);
      } catch {
        feedback.textContent = "Select and copy the command manually.";
      }
    });
  }

  wireCopy(copy, command, status);
  wireCopy(analysisCopy, analysis, status);

  document.querySelectorAll(".recipe-command").forEach(row => {
    const source = row.querySelector("code");
    const button = copy.cloneNode(true);
    button.setAttribute("aria-label", "Copy " + source.textContent);
    row.append(button);
    const feedback = document.createElement("span");
    feedback.className = "recipe-status";
    feedback.setAttribute("role", "status");
    row.append(feedback);
    wireCopy(button, source, feedback);
  });
});
