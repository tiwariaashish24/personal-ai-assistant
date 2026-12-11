(() => {
  const boxes = document.querySelector("#highlights");
  const arrows = document.querySelector("#arrows");
  const NS = "http://www.w3.org/2000/svg";

  function render(elements = []) {
    boxes.replaceChildren();
    arrows.replaceChildren();
    for (const element of elements) {
      const box = document.createElement("div");
      box.className = "target-box";
      box.style.left = `${element.x}px`;
      box.style.top = `${element.y}px`;
      box.style.width = `${element.width}px`;
      box.style.height = `${element.height}px`;
      boxes.append(box);

      const label = document.createElement("div");
      label.className = "target-label";
      label.textContent = `${element.index}. ${element.name}`;
      const centerX = element.x + element.width / 2;
      const labelY = element.y >= 44 ? element.y - 36 : element.y + element.height + 8;
      label.style.left = `${Math.max(4, Math.min(window.innerWidth - 360, centerX - 100))}px`;
      label.style.top = `${Math.max(4, labelY)}px`;
      boxes.append(label);

      const lineStartY = element.y >= 44 ? labelY + 28 : labelY;
      const lineEndY = element.y >= 44 ? element.y : element.y + Math.min(element.height, 18);
      const line = document.createElementNS(NS, "line");
      line.setAttribute("x1", String(centerX));
      line.setAttribute("y1", String(lineStartY));
      line.setAttribute("x2", String(centerX));
      line.setAttribute("y2", String(lineEndY));
      arrows.append(line);
      const head = document.createElementNS(NS, "polygon");
      const direction = element.y >= 44 ? 1 : -1;
      head.setAttribute("points", `${centerX - 7},${lineEndY - direction * 7} ${centerX + 7},${lineEndY - direction * 7} ${centerX},${lineEndY}`);
      arrows.append(head);
    }
  }

  window.lisaGuidanceOverlay?.onUpdate?.((update) => render(update?.elements || []));
})();
