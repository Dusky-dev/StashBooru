import React from "react";
import { Form } from "react-bootstrap";

interface IProcessingSwitch {
  id: string;
  label: React.ReactNode;
  help?: React.ReactNode;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}

/** A Processing on/off option laid out like the other Settings rows. */
export const ProcessingSwitch: React.FC<IProcessingSwitch> = ({
  id,
  label,
  help,
  checked,
  disabled,
  onChange,
}) => (
  <div className="processing-switch">
    <label htmlFor={id}>{label}</label>
    <Form.Switch
      id={id}
      checked={checked}
      disabled={disabled}
      onChange={(event) => onChange(event.currentTarget.checked)}
    />
    {help ? <small className="form-text text-muted">{help}</small> : null}
  </div>
);
