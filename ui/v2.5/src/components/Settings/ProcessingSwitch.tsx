import React from "react";
import { Form } from "react-bootstrap";
import { SettingHelpButton } from "./Inputs";

/** A Processing field's description, behind the native help button. */
export const FieldHelp: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => (
  <span className="processing-help">
    <SettingHelpButton>{children}</SettingHelpButton>
  </span>
);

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
    {help ? <FieldHelp>{help}</FieldHelp> : null}
    <Form.Switch
      id={id}
      checked={checked}
      disabled={disabled}
      onChange={(event) => onChange(event.currentTarget.checked)}
    />
  </div>
);
