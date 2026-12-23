import { chromium } from 'playwright';

const API = 'http://localhost:8080';
const A = 'http://localhost:3001';
const B = 'http://localhost:3002';
const C = 'http://localhost:3003';

const suffix = String(Date.now()).slice(-6);
const P1 = 'TA' + suffix;
const PB = 'TB' + suffix;
const PC = 'TC' + suffix;
const R1 = 'RA' + suffix;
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
        await api('/api/score', 'POST', {
            participant_code: c.participant_code,
            round_code: c.round_code,
            value: 0,
        });
    }
}

async function seed() {
    for (const [code, order] of [[P1, 1], [PB, 2], [PC, 3]]) {
        await api('/api/participant', 'POST', { code, order_num: order }, CHAIR);
    }
    await api('/api/round', 'POST', { code: R1, order_num: 1, max_points: 10 }, CHAIR);
    await api('/api/score', 'POST', { participant_code: P1, round_code: R1, value: 8 });
    await api('/api/score', 'POST', { participant_code: PB, round_code: R1, value: 5 });
    await api('/api/score', 'POST', { participant_code: PC, round_code: R1, value: 1 });
    await fillMissing();
    await api('/api/protocol/publish', 'POST');
    const appeal = await api('/api/appeal', 'POST', {
        participant_code: P1,
        round_code: R1,
        proposed_value: 9,
        reason: 'не учтено задание',
    }, { 'X-Profile': 'participant', 'X-Participant-Code': P1 });
    return appeal.appeal_id;
}

async function run() {
    await seed();
    const appealId = await api('/api/participant/' + P1 + '/appeals').then(list => list[0].id);
    const caseId = await api('/api/appeals').then(list => list.find(a => a.id === appealId).case_id);
    const version = await api('/api/appeals').then(list => list.find(a => a.id === appealId).version);

    const browser = await chromium.launch({ channel: 'chrome', headless: true });
    const context = await browser.newContext({ viewport: { width: 1366, height: 768 } });

    {
        const page = await context.newPage();
        await page.goto(A);
        await page.fill('#acode', P1);
        await page.click('#acodeLoad');
        await page.waitForFunction(r => document.querySelector('#a1table')?.textContent.includes(r), R1);
        const a1 = await page.textContent('#a1table');
        const sum = await page.textContent('#a2out');
        check('A: загрузка баллов показывает тур и сумму', a1.includes(R1) && a1.includes('8') && sum.includes('Действующая сумма') && sum.includes('8'), a1 + ' | ' + sum);
        await page.close();
    }

    {
        const page = await context.newPage();
        await page.goto(A + '/#a3');
        await page.fill('#a3reason', 'сохранённый текст');
        await page.click('#a3sendNow');
        const err = await page.textContent('#e-a3proposed');
        const kept = await page.inputValue('#a3reason');
        check('A: ошибка пустого балла и ввод сохранён', err.trim().length > 0 && kept === 'сохранённый текст', 'err=' + err + ' kept=' + kept);
        await page.close();
    }

    {
        const page = await context.newPage();
        await page.goto(B);
        await page.fill('#b1code', P1);
        await page.click('#b1refresh');
        await page.waitForFunction(() => document.querySelector('#b1count')?.textContent.includes('Совпадений'));
        const count = await page.textContent('#b1count');
        const rows = await page.locator('#b1table tr').count();
        let opened = '';
        if (rows > 1) {
            await page.click('#b1table tr:nth-child(2)');
            await page.waitForFunction(() => document.querySelector('#b2out')?.textContent.includes('Сумма'));
            opened = await page.textContent('#b2out');
        }
        check('B: отбор по участнику и разбор с суммой', count.includes('Совпадений: 1') && opened.includes(P1) && opened.includes('Сумма'), count + ' | ' + opened);
        await page.close();
    }

    {
        const page = await context.newPage();
        await page.goto(B + '/#b3');
        await page.fill('#b3pcode', 'НЕТ_ТАКОГО');
        await page.fill('#b3rcode', R1);
        await page.fill('#b3value', '5');
        await page.click('#b3setScore');
        await page.waitForFunction(() => (document.querySelector('#b3scoreMsg')?.textContent || '').length > 0);
        const msg = await page.textContent('#b3scoreMsg');
        const keptCode = await page.inputValue('#b3pcode');
        const keptValue = await page.inputValue('#b3value');
        check('B: ошибка балла и ввод сохранён', msg.includes('Ошибка') && keptCode === 'НЕТ_ТАКОГО' && keptValue === '5', msg + ' | ' + keptCode + ' | ' + keptValue);
        await page.close();
    }

    {
        const page = await context.newPage();
        await page.goto(C);
        await page.fill('#c1search', caseId);
        const rowText = await page.textContent('#c1table');
        await page.click('#c1table tr:nth-child(2) button');
        await page.waitForFunction(id => (document.querySelector('#c2case')?.textContent || '').includes(id), caseId);
        const c2 = await page.textContent('#c2case');
        check('C: дело открыто из C1 в C2', rowText.includes(caseId) && c2.includes(caseId), rowText + ' | ' + c2);
        await page.close();
    }

    {
        const page = await context.newPage();
        await page.goto(C + '/#c3');
        await page.waitForFunction(() => document.querySelector('#c3quota')?.value !== '');
        await page.fill('#c3quota', '0');
        await page.click('#c3savequota');
        await page.waitForFunction(() => (document.querySelector('#msg')?.textContent || '').length > 0);
        const msg = await page.textContent('#msg');
        const kept = await page.inputValue('#c3quota');
        check('C: отказ квоты 0 и ввод сохранён', msg.includes('Ошибка') && kept === '0', msg + ' | ' + kept);
        await page.close();
    }

    await browser.close();

    console.log('\nИтого: ' + (results.length - failed) + ' PASS, ' + failed + ' FAIL, дело ' + caseId + ', версия ' + version);
    if (failed > 0) process.exit(1);
}

run().catch(e => {
    console.error('Сбой прогона: ' + e.message);
    process.exit(1);
});