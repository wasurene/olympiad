import { chromium } from 'playwright';
import { readFileSync } from 'fs';

const API = 'http://localhost:8080';
const A = 'http://localhost:3001';
const B = 'http://localhost:3002';
const C = 'http://localhost:3003';

const suffix = String(Date.now()).slice(-6);
const P1 = 'EA' + suffix;
const PB = 'EB' + suffix;
const PC = 'EC' + suffix;
const R1 = 'ER' + suffix;
const R2 = 'ES' + suffix;
const CHAIR = { 'X-Profile': 'chairman' };

let failed = 0;
const results = [];

function check(name, cond, detail) {
    if (cond) {
        results.push('PASS ' + name);
        console.log('PASS ' + name);
    } else {
        failed++;
        results.push('FAIL ' + name + (detail ? ': ' + detail : ''));
        console.log('FAIL ' + name + (detail ? ': ' + detail : ''));
    }
}

async function api(path, method = 'GET', body, headers = {}) {
    const res = await fetch(API + path, {
        method,
        headers: Object.assign(body ? { 'Content-Type': 'application/json' } : {}, headers),
        body: body ? JSON.stringify(body) : undefined,
    });
    const text = await res.text();
    if (!res.ok) throw new Error(method + ' ' + path + ': ' + res.status + ' ' + text);
    try { return JSON.parse(text); } catch { return text; }
}

async function fillMissing() {
    const cells = await api('/api/missing-matrix');
    for (const c of cells) {
        await api('/api/score', 'POST', { participant_code: c.participant_code, round_code: c.round_code, value: 0 });
    }
}

async function seedDataset(score1 = 8) {
    for (const [code, order] of [[P1, 1], [PB, 2], [PC, 3]]) {
        await api('/api/participant', 'POST', { code, order_num: order }, CHAIR);
    }
    await api('/api/round', 'POST', { code: R1, order_num: 1, max_points: 10 }, CHAIR);
    await api('/api/score', 'POST', { participant_code: P1, round_code: R1, value: score1 });
    await api('/api/score', 'POST', { participant_code: PB, round_code: R1, value: 5 });
    await api('/api/score', 'POST', { participant_code: PC, round_code: R1, value: 1 });
    await api('/api/round', 'POST', { code: R2, order_num: 2, max_points: 10 }, CHAIR);
    await fillMissing();
    await api('/api/protocol/publish', 'POST');
}

async function openParticipant(page, url, code) {
    await page.goto(url);
    await page.fill('#acode', code);
    await page.click('#acodeLoad');
    await page.waitForFunction(() => (document.querySelector('#a1total')?.textContent || '').includes('Сумма'));
}

async function run() {
    await seedDataset(8);
    const browser = await chromium.launch({ channel: 'chrome', headless: true });
    const context = await browser.newContext({ viewport: { width: 1366, height: 768 }, acceptDownloads: true });

    {
        const pa = await context.newPage();
        await openParticipant(pa, A, P1);
        await pa.goto(A + '/#a3');
        await pa.selectOption('#a3round', R1);
        await pa.fill('#a3proposed', '9');
        await pa.fill('#a3reason', 'не учтено задание');
        await pa.click('#a3sendNow');
        await pa.waitForFunction(() => (document.querySelector('#a3status')?.textContent || '').includes('Отправлено'));
        await pa.click('nav button[data-screen="a4"]');
        await pa.waitForFunction(() => (document.querySelector('#a4list')?.textContent || '').includes('CASE-'));

        const appeals = await api('/api/participant/' + P1 + '/appeals');
        const appeal = appeals[0];
        const caseId = appeal.case_id;

        const pb = await context.newPage();
        await pb.goto(B + '/#b2');
        await pb.fill('#b2code', P1);
        await pb.click('#b2load');
        await pb.waitForFunction(() => (document.querySelector('#b2appeals')?.textContent || '').includes('Вернуть'));
        await pb.fill('#b2reason', 'уточните основание');
        await pb.click('text=Вернуть на правку');
        await pb.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Возвращено'));

        await pa.click('nav button[data-screen="a4"]');
        await pa.waitForFunction(() => (document.querySelector('#a4list')?.textContent || '').includes('причина возврата'));
        await pa.click('text=Исправить');
        await pa.fill('#revProposed', '10');
        await pa.fill('#revReason', 'не учтено задание, проверьте решение');
        await pa.click('#revSend');
        await pa.waitForFunction(() => (document.querySelector('#a4list')?.textContent || '').includes('версия 2'));

        await pb.click('#b2load');
        await pb.waitForFunction(() => (document.querySelector('#b2appeals')?.textContent || '').includes('Передать в C'));
        await pb.click('text=Передать в C');
        await pb.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Передано'));

        const pc = await context.newPage();
        await pc.goto(C);
        await pc.fill('#c1search', caseId);
        await pc.click('#c1table tr:nth-child(2) button');
        await pc.waitForFunction(id => (document.querySelector('#c2case')?.textContent || '').includes(id), caseId);
        await pc.fill('#c2m1code', 'J1');
        await pc.selectOption('#c2m1verdict', 'accepted');
        await pc.fill('#c2m2code', 'J2');
        await pc.selectOption('#c2m2verdict', 'accepted');
        await pc.click('#c2check');
        await pc.waitForFunction(() => !document.querySelector('#c2applyPanel').hidden);
        await pc.click('#c2apply');
        await pc.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Решение сохранено'));

        await pb.click('#b2load');
        await pb.waitForFunction(() => (document.querySelector('#b2appeals')?.textContent || '').includes('Подтвердить итог'));
        await pb.selectOption('#profile', 'председатель жюри');
        await pb.click('text=Подтвердить итог');
        await pb.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Итог подтверждён'));

        await pa.click('nav button[data-screen="a4"]');
        await pa.click('#a4refresh');
        await pa.waitForFunction(() => (document.querySelector('#a4list')?.textContent || '').includes('confirmed'));
        const a4 = await pa.textContent('#a4list');
        check('П-07: путь A→B→C→B→A, одно дело, причина, исправление, итог',
            a4.includes(caseId) && a4.includes('уточните основание') && a4.includes('версия 2') && a4.includes('confirmed'),
            a4.slice(0, 300));

        await pa.close();
        await pb.close();
        await pc.close();
    }

    {
        const page = await context.newPage();
        const offline = route => route.abort();
        {
            const page = await context.newPage();
            await page.goto(A);
            await page.fill('#acode', P1);
            await page.click('#acodeLoad');
            await page.waitForFunction(() => (document.querySelector('#a1total')?.textContent || '').includes('Сумма'));
            await page.goto(A + '/#a3');
            await page.waitForFunction(() => document.querySelectorAll('#a3round option').length > 0);
            await page.selectOption('#a3round', R1);

            const offline = route => route.abort();
            await page.route('**/api/**', offline);

            await page.fill('#a3proposed', '9');
            await page.fill('#a3reason', 'черновик один');
            await page.click('#a3save');
            await page.selectOption('#a3round', R2);
            await page.fill('#a3proposed', '7');
            await page.fill('#a3reason', 'черновик два');
            await page.click('#a3save');
            await page.waitForFunction(() => document.querySelectorAll('#a3drafts .panel').length === 2);

            await page.reload({ waitUntil: 'domcontentloaded' });
            await page.waitForFunction(() => document.querySelectorAll('#a3drafts .panel').length === 2);
            const draftsAfterReload = await page.textContent('#a3drafts');

            await page.click('#a3drafts .panel:first-child button:has-text("Отправить")');
            await page.waitForFunction(() => (document.querySelector('#a3status')?.textContent || '').includes('не отправлено'));
            const offlineMsg = await page.textContent('#a3status');

            await page.unroute('**/api/**', offline);
            const before = (await api('/api/participant/' + P1 + '/appeals')).length;
            for (let i = 0; i < 2; i++) {
                if (await page.locator('#a3drafts .panel button:has-text("Отправить")').count() > 0) {
                    await page.locator('#a3drafts .panel button:has-text("Отправить")').first().click();
                    await page.waitForTimeout(700);
                }
            }
            await page.waitForFunction(() => document.querySelectorAll('#a3drafts .panel').length === 0, null, { timeout: 10000 });
            const after = (await api('/api/participant/' + P1 + '/appeals')).length;
            check('П-08: черновики пережили перезапуск, нет ложного успеха, оба доставлены',
                draftsAfterReload.includes('черновик один') && draftsAfterReload.includes('черновик два') &&
                offlineMsg.includes('не отправлено') && after === before + 2,
                `offline="${offlineMsg}" before=${before} after=${after}`);
            // отзываем открытые заявки П-08, чтобы следующая проверка Ф-25 на P1/R1 не конфликтовала с Ф-10
            for (const a of await api('/api/participant/' + P1 + '/appeals')) {
                if (a.workflow_status === 'new') {
                    await api('/api/appeal/' + a.id, 'DELETE', undefined, { 'X-Profile': 'participant', 'X-Participant-Code': P1 });
                }
            }
            await page.close();
        }
    }

    {
        const pc = await context.newPage();
        await pc.goto(C + '/#c4');
        await pc.waitForFunction(() => (document.querySelector('#c4info')?.textContent || '').includes('снимок'));
        const infoBefore = await pc.textContent('#c4info');
        const filterCode = 'F' + suffix;
        await pc.fill('#c4code', filterCode);
        await pc.click('#c4save');
        await pc.waitForFunction(() => (document.querySelector('#c4info')?.textContent || '').includes('сохранён'));

        const pb = await context.newPage();
        await pb.goto(B + '/#b3');
        await pb.selectOption('#profile', 'председатель жюри');
        await pb.fill('#b3exportCode', filterCode);
        const [download1] = await Promise.all([
            pb.waitForEvent('download'),
            pb.click('#b3exportSaved'),
        ]);
        const csv1 = readFileSync(await download1.path(), 'utf8');

        const score = await api('/api/score', 'POST', { participant_code: P1, round_code: R1, value: 6 });
        await pb.fill('#b3pcode', P1);
        await pb.fill('#b3rcode', R1);
        await pb.fill('#b3value', '6');
        await pb.click('#b3setScore');
        await pb.waitForFunction(() => (document.querySelector('#b3scoreMsg')?.textContent || '').includes('Сохранено'));
        await pb.click('#b3publish');
        await pb.waitForFunction(() => (document.querySelector('#b3protocolMsg')?.textContent || '').includes('Опубликовано'));

        await pc.click('nav button[data-screen="c4"]');
        await pc.waitForFunction(prev => (document.querySelector('#c4info')?.textContent || '').includes('снимок') &&
            document.querySelector('#c4info').textContent !== prev, infoBefore);
        const infoAfter = await pc.textContent('#c4info');

        const [download2] = await Promise.all([
            pb.waitForEvent('download'),
            pb.click('#b3exportSaved'),
        ]);
        const csv2 = readFileSync(await download2.path(), 'utf8');

        check('П-12: старый снимок отличим от нового по версии',
            infoBefore !== infoAfter && csv1 === csv2 && csv1.split('\n')[0].includes('Код участника') && csv1.includes('\n'),
            `before="${infoBefore}" after="${infoAfter}"`);
        await pc.close();
        await pb.close();
    }

    {
        const id = await api('/api/appeal', 'POST', {
            participant_code: P1, round_code: R1, proposed_value: 10, reason: 'не учтено задание',
        }, { 'X-Profile': 'participant', 'X-Participant-Code': P1 }).then(r => r.appeal_id);
        const appealRow = (await api('/api/appeals')).find(a => a.id === id);
        await api('/api/appeal/' + id + '/review', 'POST', { action: 'pass', expected_version: appealRow.version });

        const pb = await context.newPage();
        await pb.goto(B + '/#b3');
        await pb.fill('#b3pcode', P1);
        await pb.fill('#b3rcode', R1);
        await pb.fill('#b3value', '4');
        await pb.click('#b3setScore');
        await pb.waitForFunction(() => (document.querySelector('#b3scoreMsg')?.textContent || '').includes('Сохранено'));

        const pc = await context.newPage();
        await pc.goto(C);
        await pc.fill('#c1search', appealRow.case_id);
        await pc.click('#c1table tr:nth-child(2) button');
        await pc.waitForFunction(c => (document.querySelector('#c2case')?.textContent || '').includes(c), appealRow.case_id);
        await pc.fill('#c2m1code', 'J1');
        await pc.selectOption('#c2m1verdict', 'accepted');
        await pc.fill('#c2m2code', 'J2');
        await pc.selectOption('#c2m2verdict', 'accepted');
        await pc.click('#c2check');
        await pc.waitForFunction(() => !document.querySelector('#c2applyPanel').hidden);
        await pc.click('#c2apply');
        await pc.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('основание устарело'));
        const staleMsg = await pc.textContent('#msg');
        const baseBtnVisible = await pc.isVisible('#c2refreshBase');

        await pc.click('#c2refreshBase');
        await pc.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Основание обновлено'));

        await pc.click('#c2check');
        await pc.waitForFunction(() => !document.querySelector('#c2applyPanel').hidden);
        await pc.click('#c2apply');
        await pc.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Решение сохранено'));

        await pb.goto(B + '/#b2');
        await pb.fill('#b2code', P1);
        await pb.click('#b2load');
        await pb.waitForFunction(() => (document.querySelector('#b2appeals')?.textContent || '').includes('Подтвердить итог'));
        await pb.selectOption('#profile', 'председатель жюри');
        await pb.click('text=Подтвердить итог');
        await pb.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').includes('Итог подтверждён'));

        const scores = await api('/api/participant/' + P1 + '/scores');
        check('Ф-25: устаревшее основание отклонено, обновлено, решение применено',
            staleMsg.includes('основание устарело') && baseBtnVisible && scores.total === 10,
            `msg="${staleMsg}" btn=${baseBtnVisible} total=${scores.total}`);
        await pb.close();
        await pc.close();
    }

    await browser.close();
    console.log('\nИтого e2e: ' + (results.length - failed) + ' PASS, ' + failed + ' FAIL');
    if (failed > 0) process.exit(1);
}

run().catch(e => {
    console.error('Сбой прогона: ' + e.message);
    process.exit(1);
});