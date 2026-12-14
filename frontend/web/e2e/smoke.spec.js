import { expect, test } from "@playwright/test";

// The six smoke scenarios of Frontend-Architecture.md (A-15), plus two for
// Phase 7 (browse filters, release notices). Each test is
// independent: members are new accounts made through the API.
const MANGA = "berserk";             // a catalogue title that is on MangaDex
const PASSWORD = "Smoke-test-1";

function newName() {
  return "e2e_" + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);
}

// member registers a new account and puts its session in localStorage, as
// a login would.
async function member(page, request) {
  const username = newName();
  const res = await request.post("/auth/register", { data: { username, password: PASSWORD } });
  expect(res.ok(), await res.text()).toBeTruthy();
  const auth = await res.json();
  await page.addInitScript(([token, user]) => {
    localStorage.setItem("mh_token", token);
    localStorage.setItem("mh_user", user);
  }, [auth.token, JSON.stringify(auth.user)]);
  return { username, token: auth.token };
}

test("1. a guest opens Home, opens a manga and sees the chapter list", async ({ page }) => {
  await page.goto("./#/");
  await expect(page.locator("#page-home")).toBeVisible();
  await expect(page.locator("#ongoing-row a.manga").first()).toBeVisible();
  await page.locator("#header-search input").fill("Berserk");
  await page.locator("#header-search input").press("Enter");
  await page.locator("#results a.manga").filter({ has: page.locator(".title", { hasText: /^Berserk$/ }) }).first().click();
  await expect(page.locator("#manga-head h1")).toHaveText("Berserk");
  await expect(page.locator("#reader-list .ch-row").first()).toBeVisible();
});

test("2. a guest clicks Start reading, registers and lands in the reader", async ({ page }) => {
  await page.goto("./#/manga/" + MANGA);
  await expect(page.locator("#reader-list .ch-row").first()).toBeVisible();
  await page.locator(".manga-actions .start").click();
  const dialog = page.locator("dialog#auth");
  await expect(dialog).toBeVisible();
  await dialog.locator("#show-register").click();
  await dialog.locator("#reg-username").fill(newName());
  await dialog.locator("#reg-password").fill(PASSWORD);
  await dialog.locator("#register-form button[type=submit]").click();
  await expect(page).toHaveURL(/#\/read\//);
  await expect(page.locator("#reader-pages img").first()).toBeVisible();
});

test("3. a member bookmarks a title, which appears in the library", async ({ page, request }) => {
  await member(page, request);
  await page.goto("./#/manga/" + MANGA);
  await expect(page.locator("#manga-head h1")).toHaveText("Berserk");
  await page.locator(".status-btn").click();
  await page.locator(".status-panel .menu-item", { hasText: "Plan to read" }).click();
  await expect(page.locator(".status-btn")).toHaveText(/Plan to read/);
  await page.goto("./#/library?tab=plan_to_read");
  await expect(page.locator("#library .lib-card .title", { hasText: "Berserk" })).toBeVisible();
});

test("4. reader: next chapter, then progress is saved", async ({ page, request }) => {
  const { token } = await member(page, request);
  // Page mode makes "the last page" one key press away; ltr pins the right key to "next".
  await page.addInitScript(() => localStorage.setItem("mh_reader", JSON.stringify({ mode: "single", direction: "ltr" })));
  await page.goto("./#/manga/" + MANGA);
  await page.locator("#ch-find").fill("3");
  await page.locator("#reader-list .ch-row").first().click();
  await expect(page).toHaveURL(/#\/read\//);
  const first = page.url();
  await page.keyboard.press("]");
  await expect(page).not.toHaveURL(first);
  await expect(page.locator("#reader-pages img").first()).toBeVisible();
  const name = await page.locator("#reader-chapter-name").textContent();
  const number = Math.floor(Number(name.match(/Ch\. ([\d.]+)/)[1]));
  // Turn pages until the end card shows.
  for (let i = 0; i < 120 && !(await page.locator("#reader-end").isVisible()); i++) {
    await page.keyboard.press("ArrowRight");
  }
  await expect(page.locator("#reader-end")).toBeVisible();
  await expect.poll(async () => {
    const res = await request.get("/users/library?status=", { headers: { Authorization: "Bearer " + token } });
    const entry = (await res.json()).items.find((e) => e.manga_id === MANGA);
    return entry?.current_chapter ?? 0;
  }).toBeGreaterThanOrEqual(number);
});

test("5. chat: a message sent comes back", async ({ page, request }) => {
  await member(page, request);
  await page.goto("./#/chat/general");
  await expect(page.locator("#chat-state")).toHaveText("online");
  const text = "smoke " + newName();
  await page.locator("#chat-message").fill(text);
  await page.locator("#chat-message").press("Enter");
  await expect(page.locator("#chat-log .bubble", { hasText: text })).toBeVisible();
});

test("6. at 390px no page scrolls sideways", async ({ page, request }) => {
  await member(page, request);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of ["/", "/browse", "/manga/" + MANGA, "/library", "/chat", "/settings", "/no-such-page"]) {
    await page.goto("./#" + path);
    await page.waitForLoadState("networkidle");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(overflow, path + " scrolls sideways").toBeLessThanOrEqual(0);
  }
});

test("7. browse: several genres, sort and letter come from the URL", async ({ page }) => {
  await page.goto("./#/browse?genre=Action,Fantasy&sort=chapters&letter=B");
  await expect(page.locator("#all-title")).toHaveText("Action + Fantasy manga starting with B");
  await expect(page.locator("#genre-summary")).toHaveText("Genres (2)");
  await expect(page.locator("#filter-sort")).toHaveValue("chapters");
  await expect(page.locator("#letters [aria-current]")).toHaveText("B");
  const titles = page.locator("#results a.manga .title");
  await expect(titles.first()).toBeVisible();
  for (const t of await titles.allTextContents()) expect(t.trim()[0].toUpperCase()).toBe("B");
});

test("8. a release reaches the follower's bell", async ({ page, request }) => {
  const { token } = await member(page, request);
  const add = await request.post("/users/library", {
    headers: { Authorization: "Bearer " + token },
    data: { manga_id: MANGA, status: "reading" },
  });
  expect(add.ok(), await add.text()).toBeTruthy();
  // The release must come after the server has said "ready" to this socket.
  const ready = page.waitForEvent("websocket", (ws) => ws.url().includes("/ws/notify"))
    .then((ws) => ws.waitForEvent("framereceived", (f) => String(f.payload).includes('"ready"')));
  await page.goto("./#/");
  await expect(page.locator("#bell-btn")).toHaveAttribute("aria-label", "Notifications");
  await ready;
  const login = await request.post("/auth/login", { data: { username: "admin", password: "admin123" } });
  expect(login.ok(), await login.text()).toBeTruthy();
  const admin = (await login.json()).token;
  const release = await request.post("/manga/" + MANGA + "/release", { headers: { Authorization: "Bearer " + admin } });
  expect(release.ok(), await release.text()).toBeTruthy();
  await expect(page.locator("#bell-btn")).toHaveAttribute("aria-label", "Notifications, 1 unread");
});
