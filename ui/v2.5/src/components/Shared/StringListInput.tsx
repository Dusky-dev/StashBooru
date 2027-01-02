import { faMinus } from "@fortawesome/free-solid-svg-icons";
import React, { ComponentType } from "react";
import { Button, Form, InputGroup } from "react-bootstrap";
import { Icon } from "./Icon";
import { ReorderHandle, reorderItems, useReorder } from "./Reorder";
import { LockFieldButton, useFieldLocked } from "./LockFieldButton";

interface IListInputComponentProps {
  value: string;
  setValue: (value: string) => void;
  placeholder?: string;
  className?: string;
  readOnly?: boolean;
}

interface IListInputAppendProps {
  value: string;
}

export interface IStringListInputProps {
  value: string[];
  setValue: (value: string[]) => void;
  inputComponent?: ComponentType<IListInputComponentProps>;
  appendComponent?: ComponentType<IListInputAppendProps>;
  placeholder?: string;
  className?: string;
  errors?: string;
  errorIdx?: number[];
  readOnly?: boolean;
  // defaults to true if not set
  orderable?: boolean;
}

export const StringInput: React.FC<IListInputComponentProps> = ({
  className,
  placeholder,
  value,
  setValue,
  readOnly = false,
}) => {
  return (
    <Form.Control
      className={`text-input ${className ?? ""}`}
      value={value}
      onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
        setValue(e.currentTarget.value)
      }
      placeholder={placeholder}
      readOnly={readOnly}
    />
  );
};

export const StringListInput: React.FC<IStringListInputProps> = (origProps) => {
  const locked = useFieldLocked();
  const props = locked ? { ...origProps, readOnly: true } : origProps;
  const Input = props.inputComponent ?? StringInput;
  const AppendComponent = props.appendComponent;
  // no empty row for adding values while locked, unless it is the only row
  const values =
    locked && props.value.length ? props.value : props.value.concat("");
  const { orderable = true } = props;

  function valueChanged(idx: number, value: string) {
    const newValues = props.value.slice();
    newValues[idx] = value;

    // if we cleared the last string, delete it from the array entirely
    if (!value && idx === newValues.length - 1) {
      newValues.splice(newValues.length - 1);
    }

    props.setValue(newValues);
  }

  function removeValue(idx: number) {
    const newValues = props.value.filter((_v, i) => i !== idx);

    props.setValue(newValues);
  }

  const reorder = useReorder(
    (source, target) => {
      const rows = props.value.map((value, index) => ({
        id: String(index),
        value,
      }));
      props.setValue(
        reorderItems(rows, source, target).map((row) => row.value)
      );
    },
    props.readOnly || !orderable,
    true
  );

  return (
    <>
      <div className={`string-list-input ${props.errors ? "is-invalid" : ""}`}>
        <Form.Group>
          {values.map((v, i) => (
            <InputGroup
              className={`${props.className ?? ""}${reorder.rowClass(String(i))}`}
              key={i}
              // the last row is the empty one for adding values
              {...(i < values.length - 1 ? reorder.row(String(i)) : {})}
            >
              <Input
                value={v}
                setValue={(value) => valueChanged(i, value)}
                placeholder={props.placeholder}
                className={props.errorIdx?.includes(i) ? "is-invalid" : ""}
                readOnly={props.readOnly}
              />
              {i === 0 && <LockFieldButton />}
              <InputGroup.Append>
                {AppendComponent && <AppendComponent value={v} />}
                {!props.readOnly && values.length > 2 && orderable && (
                  <ReorderHandle
                    reorder={reorder}
                    id={String(i)}
                    label={v}
                    disabled={i === values.length - 1}
                  />
                )}
                {!props.readOnly && (
                  <Button
                    variant="danger"
                    onClick={() => removeValue(i)}
                    disabled={i === values.length - 1}
                    size="sm"
                  >
                    <Icon icon={faMinus} />
                  </Button>
                )}
              </InputGroup.Append>
            </InputGroup>
          ))}
        </Form.Group>
      </div>
      <div className="invalid-feedback mt-n2">{props.errors}</div>
    </>
  );
};
