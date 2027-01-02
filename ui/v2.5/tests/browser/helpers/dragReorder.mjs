/**
 * Drag a list row by `grip` (its handle, or the row itself with a mouse) onto
 * the `target` row, with real pointer events. `shot` saves a picture mid-drag.
 */
export async function dragReorder(
  page,
  grip,
  target,
  { touch = false, cancel = false, shot } = {}
) {
  await grip.scrollIntoViewIfNeeded();
  const centre = (box) => ({
    x: box.x + box.width / 2,
    y: box.y + Math.min(box.height / 2, 20),
  });
  const from = centre(await grip.boundingBox());
  const to = centre(await target.boundingBox());
  const at = (step) => ({
    x: from.x + ((to.x - from.x) * step) / 8,
    y: from.y + ((to.y - from.y) * step) / 8,
  });
  if (touch) {
    const session = await page.context().newCDPSession(page);
    const send = (type, touchPoints) =>
      session.send("Input.dispatchTouchEvent", { type, touchPoints });
    await send("touchStart", [from]);
    for (let step = 1; step <= 8; step++) await send("touchMove", [at(step)]);
    if (shot) await page.screenshot({ path: shot });
    if (cancel) await page.keyboard.press("Escape");
    await send("touchEnd", []);
    await session.detach();
    return;
  }
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  for (let step = 1; step <= 8; step++)
    await page.mouse.move(at(step).x, at(step).y);
  if (shot) await page.screenshot({ path: shot });
  if (cancel) await page.keyboard.press("Escape");
  await page.mouse.up();
}
