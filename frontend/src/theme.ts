import {
  BrandVariants,
  Theme,
  createDarkTheme,
  createLightTheme,
} from "@fluentui/react-components";

// Cyan-azure ramp taken from the logo. brand80 on white is about 5.3:1 and
// white on brand70 about 7:1, so primary buttons and links stay readable.
export const brand: BrandVariants = {
  10: "#040F16",
  20: "#061B27",
  30: "#08273A",
  40: "#09334E",
  50: "#084063",
  60: "#064D79",
  70: "#045D95",
  80: "#0070B5",
  90: "#0B82CB",
  100: "#1695E3",
  110: "#35A4E9",
  120: "#50B3F1",
  130: "#6FC2F6",
  140: "#8ED1FA",
  150: "#AFDFFD",
  160: "#D1EDFF",
};

export const font =
  '"Segoe UI Variable Text", "Segoe UI Variable", "Segoe UI", system-ui, -apple-system, "Noto Sans", Cantarell, Ubuntu, sans-serif';

// Windows 11 uses 4px for controls and 8px for cards, dialogs and flyouts.
const shape: Partial<Theme> = {
  fontFamilyBase: font,
  borderRadiusMedium: "4px",
  borderRadiusLarge: "8px",
  borderRadiusXLarge: "8px",
};

export const lightTheme: Theme = {
  ...createLightTheme(brand),
  ...shape,
  colorNeutralBackground1: "#FBFBFB",
  colorNeutralCardBackground: "#FFFFFFB3",
};

export const darkTheme: Theme = {
  ...createDarkTheme(brand),
  ...shape,
  // brighter brand text reads better on the dark Mica base
  colorBrandForeground1: brand[110],
  colorBrandForeground2: brand[120],
  colorBrandForegroundLink: brand[120],
  colorNeutralBackground1: "#2B2B2B",
  colorNeutralCardBackground: "#FFFFFF0D",
  colorNeutralCardBackgroundHover: "#FFFFFF15",
};
