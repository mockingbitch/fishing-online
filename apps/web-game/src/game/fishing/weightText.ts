/**
 * One way to write a fish's weight for the player's own fish (result card, personal best,
 * journal), so the same fish never reads as two numbers: two decimals below 10 kg (the
 * lake's fish weigh 0.3 to 7 kg, and a personal best can beat the old one by 10 g), one
 * decimal from 10 kg.
 */
export function weightText(grams: number): string {
  const kg = grams / 1000;
  return `${kg.toFixed(kg < 10 ? 2 : 1)} kg`;
}
