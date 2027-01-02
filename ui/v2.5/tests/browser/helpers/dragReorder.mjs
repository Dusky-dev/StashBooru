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
  const start = await grip.boundingBox();
  const end = await target.boundingBox();
  const from = {
    x: start.x + start.width / 2,
    y: start.y + Math.min(start.height / 2, 20),
  };
  // The half of the target nearest the far side: below it when moving down,
  // above it when moving up.
  const to = {
    x: end.x + end.width / 2,
    y: end.y + end.height * (end.y > start.y ? 0.8 : 0.2),
  };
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
  // The picture of the row stays under the pointer, wherever the list scrolls.
  await page.waitForTimeout(120);
  const ghost = await page.locator(".reorder-ghost").boundingBox();
  if (
    !ghost ||
    to.x < ghost.x ||
    to.x > ghost.x + ghost.width ||
    to.y < ghost.y ||
    to.y > ghost.y + ghost.height
  )
    throw new Error(`row not under the pointer: ${JSON.stringify(ghost)}`);
  if (shot) await page.screenshot({ path: shot });
  if (cancel) await page.keyboard.press("Escape");
  await page.mouse.up();
}
