import type { RefObject } from 'react';

/** DOM nodes of the fishing HUD. Rendered once here; every value in them is written by the game. */
export interface FishingHudRefs {
  root: RefObject<HTMLDivElement | null>;
  prompt: RefObject<HTMLParagraphElement | null>;
  hint: RefObject<HTMLParagraphElement | null>;
  notice: RefObject<HTMLParagraphElement | null>;
  gauge: RefObject<HTMLDivElement | null>;
  fill: RefObject<HTMLDivElement | null>;
  slack: RefObject<HTMLDivElement | null>;
  dragMarker: RefObject<HTMLDivElement | null>;
  breakZone: RefObject<HTMLDivElement | null>;
  dragText: RefObject<HTMLSpanElement | null>;
  lineText: RefObject<HTMLSpanElement | null>;
  power: RefObject<HTMLDivElement | null>;
  powerFill: RefObject<HTMLDivElement | null>;
  result: RefObject<HTMLDivElement | null>;
  retrieve: RefObject<HTMLButtonElement | null>;
  zoomFrame: RefObject<HTMLDivElement | null>;
  zoomLabel: RefObject<HTMLSpanElement | null>;
  method: RefObject<HTMLButtonElement | null>;
}

interface FishingHudProps {
  /** Named `nodes`, not `refs`: each field is a ref object handed to an element, none is read here. */
  nodes: FishingHudRefs;
  /** The reel-in button. */
  onRetrieve: () => void;
  /** The fishing method button (same as B). */
  onToggleMethod: () => void;
}

/**
 * Static structure of the fishing HUD. React renders it once and never again for a
 * frame: prompt, hints, gauge, power bar and result are filled through the refs by
 * game/fishing/fishingHud.ts. Everything starts hidden; the game shows what applies.
 */
export function FishingHud({ nodes, onRetrieve, onToggleMethod }: FishingHudProps) {
  const { root, prompt, hint, notice, gauge, fill, slack, dragMarker, breakZone, dragText, lineText, power, powerFill, result, retrieve, zoomFrame, zoomLabel, method } = nodes;
  return (
    <>
      <div ref={zoomFrame} className="zoom-frame" data-testid="zoom-frame" hidden aria-hidden="true">
        <span ref={zoomLabel}>Float</span>
      </div>
      <div ref={result} className="fishing-result" data-testid="fishing-result" role="status" hidden />
      <div ref={root} className="fishing-hud" data-testid="fishing-hud" hidden>
        <p ref={notice} className="fishing-notice" data-testid="fishing-notice" role="status" hidden />
        <p ref={hint} className="fishing-hint" data-testid="fishing-hint" role="status" />
        <div ref={power} className="cast-power" data-testid="cast-power" hidden aria-label="Cast power">
          <div ref={powerFill} className="cast-power-fill" />
        </div>
        <div ref={gauge} className="tension-gauge" data-testid="tension-gauge" data-active="false" aria-label="Line tension">
          <div ref={slack} className="tension-slack" title="Slack line" />
          <div ref={breakZone} className="tension-break" title="The line breaks here" />
          <div ref={fill} className="tension-fill" data-level="ok" />
          <div ref={dragMarker} className="tension-drag" title="Drag setting" />
        </div>
        <div className="fishing-readouts">
          <span ref={dragText} data-testid="drag-text" />
          <span ref={lineText} data-testid="line-text" />
        </div>
        <p ref={prompt} className="fishing-prompt" data-testid="fishing-prompt" />
        <button
          ref={retrieve}
          type="button"
          className="fishing-retrieve"
          data-testid="fishing-retrieve"
          hidden
          onClick={(event) => {
            onRetrieve();
            // Keep Space for the game after a mouse click on the button.
            if (event.detail > 0) event.currentTarget.blur();
          }}
        >
          Reel in (R)
        </button>
        <button
          ref={method}
          type="button"
          className="fishing-method"
          data-testid="fishing-method"
          data-enabled="false"
          hidden
          title="Float or bottom fishing for the next cast. Only while the line is in."
          onClick={(event) => {
            onToggleMethod();
            if (event.detail > 0) event.currentTarget.blur();
          }}
        />
      </div>
    </>
  );
}
