import { type BooruPost, type BooruSource } from "./browser";

type RatingSource = Pick<BooruSource, "engine" | "url">;

export function normalizedRating(rating: string, source: RatingSource) {
  const value = rating.toLowerCase();
  if (value === "s")
    return supportsSensitiveRating(source) ? "sensitive" : "safe";
  if (["safe", "general", "g"].includes(value)) return "safe";
  if (["sensitive", "questionable", "explicit"].includes(value)) return value;
  if (value === "q") return "questionable";
  if (value === "e") return "explicit";
  return "unknown";
}

export function supportsSensitiveRating(source: RatingSource) {
  return (
    source.engine === "danbooru" ||
    (source.engine === "gelbooru" &&
      ![
        "rule34.xxx",
        "www.rule34.xxx",
        "api.rule34.xxx",
        "safebooru.org",
        "www.safebooru.org",
      ].includes(new URL(source.url).hostname))
  );
}

export interface PostDateLabel {
  dateTime: string;
  text: string;
  title: string;
}

// Shows a post's upload time in the viewer's time zone. Sites that give only
// a day show the day alone; Safebooru and Rule34 JSON give only a last
// change time, shown as "Updated".
export function postDateLabel(
  post: Pick<BooruPost, "postedAt" | "updatedAt">,
  locale?: string
): PostDateLabel | undefined {
  const updated = !post.postedAt;
  const value = post.postedAt || post.updatedAt;
  if (!value) return undefined;
  const dayOnly = /^\d{4}-\d{2}-\d{2}$/.test(value);
  const at = new Date(dayOnly ? `${value}T00:00:00Z` : value);
  if (Number.isNaN(at.getTime())) return undefined;
  const format = (options: Intl.DateTimeFormatOptions) => {
    try {
      return new Intl.DateTimeFormat(locale, options).format(at);
    } catch {
      return new Intl.DateTimeFormat(undefined, options).format(at);
    }
  };
  const short = dayOnly
    ? format({ dateStyle: "medium", timeZone: "UTC" })
    : format({ dateStyle: "medium", timeStyle: "short" });
  const full = dayOnly
    ? format({ dateStyle: "full", timeZone: "UTC" })
    : format({ dateStyle: "full", timeStyle: "long" });
  return {
    dateTime: value,
    text: updated ? `Updated ${short}` : short,
    title: updated
      ? `Last changed ${full}. This site does not give the upload time.`
      : `Posted ${full}`,
  };
}
