#!/usr/bin/env node
// E2E のスクリプト（run.sh）から、アプリと同じ開発用のユーザーで API を呼ぶ。
// アプリ（src/auth/firebaseJsAuth.ts の emulatorCredential）と同じ偽のトークンで Auth Emulator にサインインし、
// その ID トークンで API を呼ぶ。
//
// 使い方：
//   node e2e/api.mjs invite-code <google|apple>        世帯（最初の1つ）の招待（編集者）を作り、招待コードを出す
//   node e2e/api.mjs today-plants <google|apple> <+日数>  世帯（最初の1つ）の、今日から N 日後の「今日やること」の植物名を1行ずつ出す
//   node e2e/api.mjs weather-setup <google|apple>         天気の助言の下準備（weather-advice 7.1）：屋外の置き場所「ベランダ」を作り、
//                                                         今日が予定日の水やりつきの Olive を置き、Pothos もベランダへ移す

const apiBase = process.env.E2E_API_BASE_URL ?? 'http://localhost:8080/v1';
const emulator = process.env.E2E_AUTH_EMULATOR_HOST ?? 'localhost:9099';
const apiKey = process.env.E2E_FIREBASE_API_KEY ?? 'fake-api-key';

// アプリの emulatorCredential と同じ中身にする（同じ Firebase のユーザーになる）
const users = {
  google: {
    providerId: 'google.com',
    idToken: { sub: 'dev-google', email: 'dev-google@example.com', email_verified: true, name: '開発者（Google）' },
  },
  apple: {
    providerId: 'apple.com',
    idToken: { sub: 'dev-apple', email: 'dev-apple@example.com', email_verified: true },
  },
};

async function idTokenOf(name) {
  const user = users[name];
  if (!user) throw new Error(`ユーザーは google か apple: ${name}`);
  const postBody = new URLSearchParams({ id_token: JSON.stringify(user.idToken), providerId: user.providerId });
  const res = await fetch(`http://${emulator}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=${apiKey}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ postBody: postBody.toString(), requestUri: 'http://localhost', returnSecureToken: true }),
  });
  if (!res.ok) throw new Error(`Emulator にサインインできませんでした：${res.status} ${await res.text()}`);
  return (await res.json()).idToken;
}

async function call(token, method, path, body) {
  const res = await fetch(`${apiBase}${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) throw new Error(`${method} ${path}：${res.status} ${await res.text()}`);
  return res.json();
}

async function firstHousehold(token) {
  const { households } = await call(token, 'GET', '/households');
  if (!households?.length) throw new Error('世帯がありません');
  return households[0];
}

/** 端末のタイムゾーンでの、今日から days 日後（YYYY-MM-DD） */
function dayAfter(days) {
  const d = new Date();
  d.setDate(d.getDate() + days);
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

const [command, userName, arg] = process.argv.slice(2);
const token = await idTokenOf(userName);

if (command === 'invite-code') {
  const household = await firstHousehold(token);
  const created = await call(token, 'POST', `/households/${household.id}/invitations`, { role: 'editor' });
  console.log(created.code);
} else if (command === 'today-plants') {
  const household = await firstHousehold(token);
  const date = dayAfter(Number(arg ?? 0));
  const list = await call(token, 'GET', `/households/${household.id}/today?date=${date}`);
  for (const item of list.items) console.log(item.plant.name);
} else if (command === 'weather-setup') {
  // 暑さの助言は屋外の植物にだけ出る。置き場所と植物の移動は天気の機能ではないので、画面ではなく API で用意する
  const household = await firstHousehold(token);
  const balcony = await call(token, 'POST', `/households/${household.id}/locations`, {
    name: 'ベランダ',
    isIndoor: false,
  });
  const olive = await call(token, 'POST', `/households/${household.id}/plants`, {
    name: 'Olive',
    locationId: balcony.id,
  });
  await call(token, 'POST', `/plants/${olive.id}/tasks`, { kind: 'watering', interval: { value: 7, unit: 'day' } });
  const { plants } = await call(token, 'GET', `/households/${household.id}/plants`);
  const pothos = plants.find((p) => p.name === 'Pothos');
  if (!pothos) throw new Error('Pothos がありません');
  await call(token, 'PATCH', `/plants/${pothos.id}`, { locationId: balcony.id });
} else {
  console.error('使い方：node e2e/api.mjs <invite-code|today-plants|weather-setup> <google|apple> [+日数]');
  process.exit(2);
}
