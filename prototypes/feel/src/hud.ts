/**
 * HUD. Updated every frame through direct DOM references, never through a
 * framework state update.
 */
import { fightTuning, gear, species } from './config';
import type { Game, GameResult } from './game';

/** Right end of the tension gauge, newtons. */
const GAUGE_MAX = Math.max(gear.breakingStrengthN, gear.maxDragN) * 1.08;

function el<T extends HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error(`Missing HUD element #${id}`);
  return node as T;
}

const pct = (value: number) => `${Math.max(0, Math.min(100, (value / GAUGE_MAX) * 100)).toFixed(1)}%`;

export interface HudOptions {
  blind: boolean;
  revealed: boolean;
  hints: boolean;
  showStats: boolean;
}

export class Hud {
  private prompt = el('prompt');
  private hint = el('hint');
  private power = el('power');
  private powerFill = el('power-fill');
  private gauge = el('gauge');
  private fill = el('tension-fill');
  private danger = el('tension-danger');
  private slack = el('tension-slack');
  private dragMarker = el('drag-marker');
  private dragText = el('drag-text');
  private lineText = el('line-text');
  private result = el('result');
  private zoomFrame = el('zoom-frame');
  private stats = el('stats');
  private top = el('topbar');
  private lastResultKey = '';

  update(game: Game, opts: HudOptions): void {
    const phase = game.phase;
    const fight = game.fight;
    const fighting = phase === 'FIGHTING' && fight !== null;

    // Prompt line.
    let prompt = '';
    if (phase === 'IDLE') prompt = 'Giữ chuột trái để lấy đà, thả ra để ném';
    else if (phase === 'CHARGING') prompt = 'Thả ra để ném';
    else if (phase === 'WAITING' || phase === 'BITING') prompt = 'Quan sát phao · Nhấn chuột trái để giật cần';
    else if (fighting) prompt = 'Giữ chuột trái: thu dây · Lăn chuột hoặc W/S: chỉnh hãm';
    else if (phase === 'RESULT') prompt = 'Nhấn chuột trái để câu tiếp';
    this.prompt.textContent = prompt;

    // Coaching hint during the fight.
    let hint = '';
    if (fighting && opts.hints) {
      const strain = fight.tension / fight.breakN;
      if (fight.lineOut > gear.spoolCapacityM * 0.85) hint = 'Sắp hết dây trong máy – siết hãm!';
      else if (strain > 0.85) hint = 'Sắp đứt dây – nới hãm!';
      else if (fight.wearing) hint = 'Cá đang kéo dây – ngừng thu, dây sẽ yếu đi!';
      else if (fight.tension < fightTuning.slackTensionN) hint = 'Dây chùng – thu dây ngay!';
      else if (fight.exhausted) hint = 'Cá đã đuối – kéo vào bờ!';
      else if (fight.slipping && fight.reelSpeed > 0) hint = 'Cá nặng, hãm đang trượt – siết hãm để kéo được';
    }
    this.hint.textContent = hint;

    // Cast power.
    this.power.style.display = phase === 'CHARGING' ? 'block' : 'none';
    this.powerFill.style.width = `${(game.castPower * 100).toFixed(0)}%`;

    // Tension gauge.
    this.gauge.style.opacity = fighting ? '1' : '0.35';
    const tension = fighting ? fight.tension : 0;
    const breakN = fighting ? fight.breakN : gear.breakingStrengthN;
    const strain = tension / breakN;
    this.fill.style.width = pct(tension);
    this.fill.style.background = strain > 0.85 ? '#e5484d' : strain > 0.6 ? '#f0b429' : '#3fb96b';
    this.danger.style.left = pct(breakN);
    this.slack.style.width = pct(fightTuning.slackTensionN);
    this.dragMarker.style.left = pct(game.dragN);
    this.dragText.textContent = `Hãm: ${game.dragN.toFixed(0)} N`;
    this.lineText.textContent = fighting
      ? `Dây ra: ${fight.lineOut.toFixed(1)} / ${gear.spoolCapacityM} m`
      : '';

    // Float zoom frame.
    this.zoomFrame.style.display = phase === 'WAITING' || phase === 'BITING' ? 'block' : 'none';

    // Result card.
    const result = phase === 'RESULT' ? game.result : null;
    const key = result ? `${game.stats.casts}:${result.outcome}:${opts.blind}:${opts.revealed}` : '';
    if (key !== this.lastResultKey) {
      this.lastResultKey = key;
      this.result.style.display = result ? 'block' : 'none';
      this.result.textContent = result ? resultText(result, opts) : '';
      this.result.dataset.outcome = result?.outcome ?? '';
    }

    // Top bar.
    const flags: string[] = [];
    if (opts.blind) flags.push('Thử mù: BẬT');
    if (game.forcedSpecies) flags.push(`Loài cố định: ${opts.blind ? '???' : species[game.forcedSpecies].nameVi}`);
    if (!opts.hints) flags.push('Gợi ý: TẮT');
    this.top.textContent = flags.join(' · ');

    // Stats panel.
    this.stats.style.display = opts.showStats ? 'block' : 'none';
    if (opts.showStats) this.stats.textContent = statsText(game, opts.blind);
  }
}

function resultText(result: GameResult, opts: HudOptions): string {
  const name = result.speciesId ? species[result.speciesId].nameVi : '';
  const hidden = opts.blind && !opts.revealed;
  switch (result.outcome) {
    case 'LANDED':
      return hidden
        ? 'Bắt được cá! Đó là loài nào? Nhấn R để xem.'
        : `Bắt được ${name} ${result.weightKg!.toFixed(1)} kg sau ${result.fightS!.toFixed(0)} giây`;
    case 'LINE_BREAK': {
      const why =
        result.breakCause === 'spool'
          ? 'Hết dây trong máy nên đứt dây!'
          : result.breakCause === 'worn'
            ? 'Đứt dây – dây đã yếu vì thu trong lúc cá kéo.'
            : 'Đứt dây – hãm quá chặt so với sức cá.';
      return hidden ? `${why} Nhấn R để xem loài cá.` : `${why} Con ${name} đã thoát.`;
    }
    case 'HOOK_LOST':
      return hidden ? 'Cá sổng mất – dây chùng quá lâu. Nhấn R để xem loài cá.' : `${name} sổng mất – dây chùng quá lâu.`;
    case 'MISS_EARLY':
      return 'Giật sớm quá – cá chưa ăn mồi.';
    case 'MISS_LATE':
      return 'Giật muộn – cá đã nhả mồi.';
    case 'BAIT_STOLEN':
      return 'Cá ăn hết mồi rồi.';
    case 'NO_FISH':
      return 'Chưa có cá cắn.';
  }
}

function statsText(game: Game, blind: boolean): string {
  const s = game.stats;
  const first = s.timeToFirstCatchS === null ? 'chưa có' : `${s.timeToFirstCatchS.toFixed(0)} giây`;
  const lines = [
    'THỐNG KÊ PHIÊN CHƠI (Tab để ẩn, C để chép)',
    `Thời gian chơi: ${game.playTime.toFixed(0)} giây`,
    `Con cá đầu tiên sau: ${first}`,
    `Số lần ném: ${s.casts}   Cá cắn: ${s.bites}   Mắc câu: ${s.hooked}`,
    blind
      ? `Bắt được: ${s.landed.tilapia + s.landed.common_carp + s.landed.grass_carp} (ẩn loài khi thử mù; nhấn C để chép đủ)`
      : `Bắt được – rô phi: ${s.landed.tilapia}, chép: ${s.landed.common_carp}, trắm cỏ: ${s.landed.grass_carp}`,
    `Giật sớm: ${s.missEarly}   Giật muộn: ${s.missLate}   Mất mồi: ${s.baitStolen}   Giật khi chưa có cá: ${s.noFish}`,
    `Đứt dây: ${s.lineBreaks}   Sổng cá: ${s.hookLost}`,
    '',
    'Các lần fight:',
    ...s.fights.map(
      (f, i) =>
        blind
          ? `${i + 1}. ??? – ${f.outcome} – ${f.fightS.toFixed(0)} giây`
          : `${i + 1}. ${species[f.speciesId].nameVi} ${f.weightKg.toFixed(1)} kg – ${f.outcome} – ${f.fightS.toFixed(0)} giây`,
    ),
  ];
  return lines.join('\n');
}

export function statsJson(game: Game): string {
  return JSON.stringify({ playTimeS: Math.round(game.playTime), ...game.stats }, null, 2);
}
