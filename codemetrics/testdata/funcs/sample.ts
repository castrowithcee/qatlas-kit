export interface Shape { area(): number }

export class Box<T> implements Shape {
  private size?: number;

  area(): number {
    const s = this.size ?? 0;
    return s > 0 && s < 9 ? s * s : 0;
  }

  @Input() label = "{";

  @Log("area")
  scale = (k: number): Box<T> => {
    if (k) {
      return this;
    }
    return this;
  };
}

export function parse(text: string, opt?: { strict: boolean }): string[] {
  try {
    return text.split(",");
  } catch (e) {
    return [];
  }
}
