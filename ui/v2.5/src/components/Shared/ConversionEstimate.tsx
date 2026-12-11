import React from "react";
import { Alert, Table } from "react-bootstrap";
import {
  ConversionDiskReservation,
  ConversionEstimate,
} from "./mediaConversion";

export function reviewBytes(value: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  const index = Math.min(
    units.length - 1,
    Math.max(0, Math.floor(Math.log2(Math.max(1, Math.abs(value))) / 10))
  );
  return `${(value / 1024 ** index).toLocaleString(undefined, { maximumFractionDigits: 2 })} ${units[index]}`;
}

export const ConversionEstimateView: React.FC<{
  estimate?: ConversionEstimate;
  reservation?: ConversionDiskReservation;
}> = ({ estimate, reservation }) => (
  <>
    <h5>Estimate</h5>
    <p>
      Estimates measure a sample and delete its outputs. They do not change
      active files and cannot be applied.
    </p>
    <details className="settings-details mb-3">
      <summary>How estimates work</summary>
      <p>
        Up to 24 complete sample conversions cover input format, animation
        status (including uninspected files) and size bands, using size
        quantiles within each band.
      </p>
    </details>
    {estimate && (
      <>
        <Alert variant={estimate.covered ? "info" : "warning"}>
          {estimate.sampled}/{estimate.total} files sampled.{" "}
          {estimate.covered ? (
            <>
              Estimated eligible savings:{" "}
              {reviewBytes(estimate.estimatedSavedBytes)}. Observed sample
              envelope: {reviewBytes(estimate.observedLowBytes)}–
              {reviewBytes(estimate.observedHighBytes)}.
            </>
          ) : (
            "Some strata/targets failed or were not covered; no whole-selection savings estimate is available."
          )}{" "}
          The observed envelope is not a confidence interval or a guarantee.
        </Alert>
        <details>
          <summary>Sample coverage</summary>
          <Table responsive size="sm">
            <thead>
              <tr>
                <th>Stratum</th>
                <th>Files</th>
                <th>Sampled</th>
                <th>Failed</th>
              </tr>
            </thead>
            <tbody>
              {estimate.strata.map((s) => (
                <tr key={s.name}>
                  <td>{s.name}</td>
                  <td>{s.count}</td>
                  <td>{s.sampled}</td>
                  <td>{s.failed}</td>
                </tr>
              ))}
            </tbody>
          </Table>
        </details>
      </>
    )}
    {reservation && (
      <p className="text-muted">
        Disk reservation: {reviewBytes(reservation.requiredBytes)} (
        {reviewBytes(reservation.outputBytes)} proposed output,{" "}
        {reviewBytes(reservation.stagingBytes)} staging,{" "}
        {reviewBytes(reservation.backupBytes)} original backups). Output/staging
        reservations use twice the source bytes each. This is a conservative
        planning estimate; codec temporary usage and actual output sizes can
        vary.
      </p>
    )}
  </>
);
