import type { IStashBooruChange } from "src/components/Dialogs/startupNotes";
import v110 from "./1.1.0.md";
import v111 from "./1.1.1.md";
import v112 from "./1.1.2.md";
import v113 from "./1.1.3.md";
import v120 from "./1.2.0.md";
import v130 from "./1.3.0.md";
import v140 from "./1.4.0.md";
import v150 from "./1.5.0.md";
import v151 from "./1.5.1.md";
import v160 from "./1.6.0.md";
import v161 from "./1.6.1.md";
import v162 from "./1.6.2.md";
import v170 from "./1.7.0.md";
import v180 from "./1.8.0.md";
import v190 from "./1.9.0.md";
import v1100 from "./1.10.0.md";
import v1110 from "./1.11.0.md";
import v1120 from "./1.12.0.md";
import v1130 from "./1.13.0.md";
import v1140 from "./1.14.0.md";
import v1150 from "./1.15.0.md";
import v1160 from "./1.16.0.md";
import v1170 from "./1.17.0.md";
import v1180 from "./1.18.0.md";
import v1190 from "./1.19.0.md";
import v1200 from "./1.20.0.md";
import v1210 from "./1.21.0.md";
import v1220 from "./1.22.0.md";
import v1230 from "./1.23.0.md";
import v1240 from "./1.24.0.md";
import v1250 from "./1.25.0.md";
import v1260 from "./1.26.0.md";
import v1270 from "./1.27.0.md";
import v1271 from "./1.27.1.md";
import v1280 from "./1.28.0.md";
import v1290 from "./1.29.0.md";
import v1291 from "./1.29.1.md";
import v1292 from "./1.29.2.md";
import v1293 from "./1.29.3.md";
import v1300 from "./1.30.0.md";
import v1310 from "./1.31.0.md";
import v1320 from "./1.32.0.md";
import v1330 from "./1.33.0.md";
import v1331 from "./1.33.1.md";
import v1340 from "./1.34.0.md";
import v1350 from "./1.35.0.md";
import v1360 from "./1.36.0.md";
import v1370 from "./1.37.0.md";
import v1380 from "./1.38.0.md";
import v1390 from "./1.39.0.md";
import v1400 from "./1.40.0.md";
import v1410 from "./1.41.0.md";
import v1420 from "./1.42.0.md";
import v1430 from "./1.43.0.md";
import v1440 from "./1.44.0.md";
import v1441 from "./1.44.1.md";
import v1450 from "./1.45.0.md";
import v1460 from "./1.46.0.md";
import v1461 from "./1.46.1.md";
import v1470 from "./1.47.0.md";
import v1480 from "./1.48.0.md";
import v1490 from "./1.49.0.md";
import v1500 from "./1.50.0.md";
import v1501 from "./1.50.1.md";
import v1502 from "./1.50.2.md";
import v1503 from "./1.50.3.md";
import v1504 from "./1.50.4.md";
import v1505 from "./1.50.5.md";
import v1506 from "./1.50.6.md";
import v1507 from "./1.50.7.md";
import v1510 from "./1.51.0.md";
import v1520 from "./1.52.0.md";
import v1530 from "./1.53.0.md";
import v1540 from "./1.54.0.md";
import v1550 from "./1.55.0.md";
import v1551 from "./1.55.1.md";
import v1552 from "./1.55.2.md";
import v1560 from "./1.56.0.md";
import v1570 from "./1.57.0.md";
import v1580 from "./1.58.0.md";
import v1590 from "./1.59.0.md";
import v1600 from "./1.60.0.md";
import v1610 from "./1.61.0.md";
import v1620 from "./1.62.0.md";
import v1630 from "./1.63.0.md";
import v1680 from "./1.68.0.md";
import v1631 from "./1.63.1.md";
import v1632 from "./1.63.2.md";
import v1633 from "./1.63.3.md";
import v1634 from "./1.63.4.md";
import v1640 from "./1.64.0.md";
import v1650 from "./1.65.0.md";
import v1660 from "./1.66.0.md";
import v1670 from "./1.67.0.md";
import v1681 from "./1.68.1.md";
import v1690 from "./1.69.0.md";
import v1691 from "./1.69.1.md";
import v1692 from "./1.69.2.md";
import v1693 from "./1.69.3.md";
import v1700 from "./1.70.0.md";
import v1710 from "./1.71.0.md";
import v1711 from "./1.71.1.md";
import v1712 from "./1.71.2.md";
import v1713 from "./1.71.3.md";
import v1720 from "./1.72.0.md";
import v1721 from "./1.72.1.md";
import v1722 from "./1.72.2.md";
import v1730 from "./1.73.0.md";
import v1731 from "./1.73.1.md";
import v1740 from "./1.74.0.md";
import v1741 from "./1.74.1.md";
import v1750 from "./1.75.0.md";
import v1760 from "./1.76.0.md";
import v1761 from "./1.76.1.md";

// Newest first. Every user-visible change bumps
// internal/build/stashbooru-version.txt and adds an entry here.
export const stashBooruChangelog: IStashBooruChange[] = [
  { version: "1.76.1", date: "2027-01-02", content: v1761 },
  { version: "1.76.0", date: "2027-01-02", content: v1760 },
  { version: "1.75.0", date: "2027-01-01", content: v1750 },
  { version: "1.74.1", date: "2026-12-26", content: v1741 },
  { version: "1.74.0", date: "2026-12-25", content: v1740 },
  { version: "1.73.1", date: "2026-12-25", content: v1731 },
  { version: "1.73.0", date: "2026-12-25", content: v1730 },
  { version: "1.72.2", date: "2026-12-25", content: v1722 },
  { version: "1.72.1", date: "2026-12-24", content: v1721 },
  { version: "1.72.0", date: "2026-12-24", content: v1720 },
  { version: "1.71.3", date: "2026-12-24", content: v1713 },
  { version: "1.71.2", date: "2026-12-23", content: v1712 },
  { version: "1.71.1", date: "2026-12-23", content: v1711 },
  { version: "1.71.0", date: "2026-12-23", content: v1710 },
  { version: "1.70.0", date: "2026-12-23", content: v1700 },
  { version: "1.69.3", date: "2026-12-23", content: v1693 },
  { version: "1.69.2", date: "2026-12-23", content: v1692 },
  { version: "1.69.1", date: "2026-12-22", content: v1691 },
  { version: "1.69.0", date: "2026-12-22", content: v1690 },
  { version: "1.68.1", date: "2026-12-22", content: v1681 },
  { version: "1.68.0", date: "2026-12-22", content: v1680 },
  { version: "1.67.0", date: "2026-12-22", content: v1670 },
  { version: "1.66.0", date: "2026-12-22", content: v1660 },
  { version: "1.65.0", date: "2026-12-22", content: v1650 },
  { version: "1.64.0", date: "2026-12-22", content: v1640 },
  { version: "1.63.4", date: "2026-12-22", content: v1634 },
  { version: "1.63.3", date: "2026-12-22", content: v1633 },
  { version: "1.63.2", date: "2026-12-22", content: v1632 },
  { version: "1.63.1", date: "2026-12-22", content: v1631 },
  { version: "1.63.0", date: "2026-12-16", content: v1630 },
  { version: "1.62.0", date: "2026-12-16", content: v1620 },
  { version: "1.61.0", date: "2026-12-16", content: v1610 },
  { version: "1.60.0", date: "2026-12-16", content: v1600 },
  { version: "1.59.0", date: "2026-12-16", content: v1590 },
  { version: "1.58.0", date: "2026-12-16", content: v1580 },
  { version: "1.57.0", date: "2026-12-16", content: v1570 },
  { version: "1.56.0", date: "2026-12-16", content: v1560 },
  { version: "1.55.2", date: "2026-12-16", content: v1552 },
  { version: "1.55.1", date: "2026-12-16", content: v1551 },
  { version: "1.55.0", date: "2026-12-15", content: v1550 },
  { version: "1.54.0", date: "2026-12-15", content: v1540 },
  { version: "1.53.0", date: "2026-12-15", content: v1530 },
  { version: "1.52.0", date: "2026-12-15", content: v1520 },
  { version: "1.51.0", date: "2026-12-15", content: v1510 },
  { version: "1.50.7", date: "2026-12-15", content: v1507 },
  { version: "1.50.6", date: "2026-12-15", content: v1506 },
  { version: "1.50.5", date: "2026-12-13", content: v1505 },
  { version: "1.50.4", date: "2026-12-13", content: v1504 },
  { version: "1.50.3", date: "2026-12-13", content: v1503 },
  { version: "1.50.2", date: "2026-12-13", content: v1502 },
  { version: "1.50.1", date: "2026-12-13", content: v1501 },
  { version: "1.50.0", date: "2026-12-13", content: v1500 },
  { version: "1.49.0", date: "2026-12-12", content: v1490 },
  { version: "1.48.0", date: "2026-12-12", content: v1480 },
  { version: "1.47.0", date: "2026-12-12", content: v1470 },
  { version: "1.46.1", date: "2026-12-12", content: v1461 },
  { version: "1.46.0", date: "2026-12-12", content: v1460 },
  { version: "1.45.0", date: "2026-12-12", content: v1450 },
  { version: "1.44.1", date: "2026-12-12", content: v1441 },
  { version: "1.44.0", date: "2026-12-12", content: v1440 },
  { version: "1.43.0", date: "2026-12-12", content: v1430 },
  { version: "1.42.0", date: "2026-12-12", content: v1420 },
  { version: "1.41.0", date: "2026-12-12", content: v1410 },
  { version: "1.40.0", date: "2026-12-11", content: v1400 },
  { version: "1.39.0", date: "2026-12-11", content: v1390 },
  { version: "1.38.0", date: "2026-12-11", content: v1380 },
  { version: "1.37.0", date: "2026-12-11", content: v1370 },
  { version: "1.36.0", date: "2026-12-11", content: v1360 },
  { version: "1.35.0", date: "2026-12-11", content: v1350 },
  { version: "1.34.0", date: "2026-12-10", content: v1340 },
  { version: "1.33.1", date: "2026-12-10", content: v1331 },
  { version: "1.33.0", date: "2026-12-10", content: v1330 },
  { version: "1.32.0", date: "2026-12-10", content: v1320 },
  { version: "1.31.0", date: "2026-12-10", content: v1310 },
  { version: "1.30.0", date: "2026-12-08", content: v1300 },
  { version: "1.29.3", date: "2026-12-08", content: v1293 },
  { version: "1.29.2", date: "2026-12-08", content: v1292 },
  { version: "1.29.1", date: "2026-12-04", content: v1291 },
  { version: "1.29.0", date: "2026-12-04", content: v1290 },
  { version: "1.28.0", date: "2026-12-04", content: v1280 },
  { version: "1.27.1", date: "2026-12-04", content: v1271 },
  { version: "1.27.0", date: "2026-12-04", content: v1270 },
  { version: "1.26.0", date: "2026-11-27", content: v1260 },
  { version: "1.25.0", date: "2026-11-26", content: v1250 },
  { version: "1.24.0", date: "2026-11-23", content: v1240 },
  { version: "1.23.0", date: "2026-11-23", content: v1230 },
  { version: "1.22.0", date: "2026-11-23", content: v1220 },
  { version: "1.21.0", date: "2026-11-23", content: v1210 },
  { version: "1.20.0", date: "2026-11-23", content: v1200 },
  { version: "1.19.0", date: "2026-11-23", content: v1190 },
  { version: "1.18.0", date: "2026-11-23", content: v1180 },
  { version: "1.17.0", date: "2026-11-23", content: v1170 },
  { version: "1.16.0", date: "2026-11-23", content: v1160 },
  { version: "1.15.0", date: "2026-11-23", content: v1150 },
  { version: "1.14.0", date: "2026-11-23", content: v1140 },
  { version: "1.13.0", date: "2026-11-23", content: v1130 },
  { version: "1.12.0", date: "2026-11-23", content: v1120 },
  { version: "1.11.0", date: "2026-11-23", content: v1110 },
  { version: "1.10.0", date: "2026-11-22", content: v1100 },
  { version: "1.9.0", date: "2026-11-22", content: v190 },
  { version: "1.8.0", date: "2026-11-21", content: v180 },
  { version: "1.7.0", date: "2026-11-21", content: v170 },
  { version: "1.6.2", date: "2026-11-20", content: v162 },
  { version: "1.6.1", date: "2026-11-20", content: v161 },
  { version: "1.6.0", date: "2026-11-20", content: v160 },
  { version: "1.5.1", date: "2026-11-20", content: v151 },
  { version: "1.5.0", date: "2026-11-20", content: v150 },
  { version: "1.4.0", date: "2026-11-19", content: v140 },
  { version: "1.3.0", date: "2026-11-19", content: v130 },
  { version: "1.2.0", date: "2026-11-19", content: v120 },
  { version: "1.1.3", date: "2026-11-19", content: v113 },
  { version: "1.1.2", date: "2026-11-19", content: v112 },
  { version: "1.1.1", date: "2026-11-19", content: v111 },
  { version: "1.1.0", date: "2026-11-19", content: v110 },
];
